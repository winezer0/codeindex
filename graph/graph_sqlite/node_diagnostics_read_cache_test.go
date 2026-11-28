package graph_sqlite

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// frozenDiagnosticReadRestore retains the pre-cache restoration and validation order.
func frozenDiagnosticReadRestore(meta map[string]any, digest, payload []byte) (map[string]any, error) {
	if digest == nil {
		if len(payload) != 0 {
			return nil, errors.New(nodeDiagnosticMissingHash)
		}
		return meta, nil
	}
	if len(digest) != sha256.Size {
		return nil, errors.New(nodeDiagnosticHashSize)
	}
	if len(payload) == 0 {
		return nil, errors.New(nodeDiagnosticMissingData)
	}
	if _, present := meta[basetypes.MetaValueFlowDiagnostics]; present {
		return nil, errors.New(nodeDiagnosticDuplicate)
	}
	sum := sha256.Sum256(payload)
	if !bytes.Equal(sum[:], digest) {
		return nil, errors.New(nodeDiagnosticHashMismatch)
	}
	value, err := frozenDiagnosticReadDecode(payload)
	if err != nil {
		return nil, err
	}
	restored := make(map[string]any, len(meta)+1)
	for key, child := range meta {
		restored[key] = child
	}
	restored[basetypes.MetaValueFlowDiagnostics] = normalizeMetaValue(basetypes.MetaValueFlowDiagnostics, value)
	return restored, nil
}

// frozenDiagnosticReadDecode retains UseNumber and the complete trailing-input check.
func frozenDiagnosticReadDecode(payload []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf(nodeDiagnosticDecodeError, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf(nodeDiagnosticDecodeError, err)
		}
		return nil, errors.New(nodeDiagnosticExtraValue)
	}
	return value, nil
}

// diagnosticReadInput groups complete row-local inputs for differential assertions.
type diagnosticReadInput struct {
	meta            map[string]any
	digest, payload []byte
	scopeID         string
}

// diagnosticReadPayload constructs a valid digest without assuming a diagnostic shape.
func diagnosticReadPayload(payload string) diagnosticReadInput {
	data := []byte(payload)
	sum := sha256.Sum256(data)
	return diagnosticReadInput{meta: map[string]any{"ordinary": "retained"}, digest: sum[:], payload: data, scopeID: "scope-a"}
}

// assertDiagnosticReadParity compares complete values, messages, and JSON error details.
func assertDiagnosticReadParity(t testing.TB, cache *nodeDiagnosticReadCache, input diagnosticReadInput) map[string]any {
	t.Helper()
	want, wantErr := frozenDiagnosticReadRestore(input.meta, input.digest, input.payload)
	got, gotErr := restoreNodeDiagnosticMetaWithCache(input.meta, input.digest, input.payload, input.scopeID, cache)
	if !reflect.DeepEqual(got, want) || fmt.Sprint(gotErr) != fmt.Sprint(wantErr) {
		t.Fatalf("restored = %#v, %v; frozen = %#v, %v", got, gotErr, want, wantErr)
	}
	for _, sentinel := range []error{io.EOF, io.ErrUnexpectedEOF} {
		if errors.Is(gotErr, sentinel) != errors.Is(wantErr, sentinel) {
			t.Fatalf("classification for %v differs: %v; frozen %v", sentinel, gotErr, wantErr)
		}
	}
	var gotSyntax, wantSyntax *json.SyntaxError
	if errors.As(gotErr, &gotSyntax) != errors.As(wantErr, &wantSyntax) {
		t.Fatalf("syntax classification differs: %v; frozen %v", gotErr, wantErr)
	}
	if gotSyntax != nil && gotSyntax.Offset != wantSyntax.Offset {
		t.Fatalf("syntax offset = %d, frozen = %d", gotSyntax.Offset, wantSyntax.Offset)
	}
	return got
}

// TestNodeDiagnosticReadCacheEquivalence covers exact values on misses and hits.
func TestNodeDiagnosticReadCacheEquivalence(t *testing.T) {
	for _, payload := range []string{
		`null`, `[]`, `{}`, `true`, `"scalar"`, `0`, `-0`, `2.75`,
		`9007199254740993`, `9223372036854775807`, `1e3`,
		`[{"code":"binding","count":17},{"code":"binding","count":2},{"code":"binding","count":17}]`,
		`{"nested":{"count":9007199254740993,"fraction":1.25,"arg_names":["left","right"]},"empty":[],"null":null}`,
		`{"count":1,"count":2,"escaped":"\\n\u4e2d"}`,
	} {
		t.Run(payload, func(t *testing.T) {
			cache := &nodeDiagnosticReadCache{}
			input := diagnosticReadPayload(payload)
			assertDiagnosticReadParity(t, cache, input)
			assertDiagnosticReadParity(t, cache, input)
			if len(cache.values) != 1 || cache.payloadBytes != len(input.payload) {
				t.Fatalf("cache entries/bytes = %d/%d, want 1/%d", len(cache.values), cache.payloadBytes, len(input.payload))
			}
		})
	}
	for _, input := range []diagnosticReadInput{{}, {meta: map[string]any{"ordinary": 7}}, {meta: map[string]any{basetypes.MetaValueFlowDiagnostics: nil}}} {
		assertDiagnosticReadParity(t, &nodeDiagnosticReadCache{}, input)
	}
	assertDiagnosticReadParity(t, nil, diagnosticReadPayload(`[{"count":3}]`))
}

// TestNodeDiagnosticReadCacheOwnership keeps cached raw templates private and numeric.
func TestNodeDiagnosticReadCacheOwnership(t *testing.T) {
	input := diagnosticReadPayload(`{"count":9007199254740993,"arg_names":["left","right"],"nested":{"values":[1,{"line":2}]}}`)
	cache := &nodeDiagnosticReadCache{}
	first := assertDiagnosticReadParity(t, cache, input)
	value := first[basetypes.MetaValueFlowDiagnostics].(map[string]any)
	if got, ok := value["count"].(int); !ok || int64(got) != 9007199254740993 {
		t.Fatalf("exact diagnostic count = %#v", value["count"])
	}
	value["arg_names"].([]string)[0] = "changed"
	children := value["nested"].(map[string]any)["values"].([]any)
	children[0] = -1
	children[1].(map[string]any)["line"] = -2
	value["count"] = -3
	second := assertDiagnosticReadParity(t, cache, input)
	second[basetypes.MetaValueFlowDiagnostics].(map[string]any)["arg_names"].([]string)[1] = "changed again"
	assertDiagnosticReadParity(t, cache, input)
	identity := nodeDiagnosticIdentity{scopeID: input.scopeID, digest: sha256.Sum256(input.payload)}
	raw := cache.values[identity].(map[string]any)
	if raw["count"] != json.Number("9007199254740993") || !reflect.DeepEqual(raw["arg_names"], []any{"left", "right"}) {
		t.Fatalf("cache retained normalized or exposed metadata: %#v", raw)
	}
	if _, present := input.meta[basetypes.MetaValueFlowDiagnostics]; present {
		t.Fatal("restoration changed the input metadata map")
	}
}

// TestNodeDiagnosticReadCacheScope isolates equal digests by their full scope identity.
func TestNodeDiagnosticReadCacheScope(t *testing.T) {
	cache := &nodeDiagnosticReadCache{}
	input := diagnosticReadPayload(`[{"count":7}]`)
	assertDiagnosticReadParity(t, cache, input)
	input.scopeID = "scope-b"
	input.meta = map[string]any{"ordinary": "different row"}
	assertDiagnosticReadParity(t, cache, input)
	input.scopeID = ""
	assertDiagnosticReadParity(t, cache, input)
	if len(cache.values) != 3 || cache.payloadBytes != len(input.payload)*3 {
		t.Fatalf("scope-local entries/bytes = %d/%d", len(cache.values), cache.payloadBytes)
	}
}

// TestNodeDiagnosticReadCacheCorruption preserves checks after successful cache priming.
func TestNodeDiagnosticReadCacheCorruption(t *testing.T) {
	valid := diagnosticReadPayload(`[{"count":7}]`)
	cases := []struct {
		name   string
		mutate func(diagnosticReadInput) diagnosticReadInput
	}{
		{name: "missing digest", mutate: func(v diagnosticReadInput) diagnosticReadInput { v.digest = nil; return v }},
		{name: "empty digest", mutate: func(v diagnosticReadInput) diagnosticReadInput { v.digest = []byte{}; return v }},
		{name: "short digest", mutate: func(v diagnosticReadInput) diagnosticReadInput { v.digest = v.digest[:sha256.Size-1]; return v }},
		{name: "missing payload", mutate: func(v diagnosticReadInput) diagnosticReadInput { v.payload = nil; return v }},
		{name: "inline diagnostics", mutate: func(v diagnosticReadInput) diagnosticReadInput {
			v.meta = map[string]any{basetypes.MetaValueFlowDiagnostics: nil}
			return v
		}},
		{name: "changed payload on hit", mutate: func(v diagnosticReadInput) diagnosticReadInput { v.payload = []byte(`[{"count":8}]`); return v }},
		{name: "inline precedes hash mismatch", mutate: func(v diagnosticReadInput) diagnosticReadInput {
			v.meta = map[string]any{basetypes.MetaValueFlowDiagnostics: nil}
			v.payload = []byte(`null`)
			return v
		}},
		{name: "size precedes missing payload", mutate: func(v diagnosticReadInput) diagnosticReadInput { v.digest = []byte{}; v.payload = nil; return v }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			cache := &nodeDiagnosticReadCache{}
			assertDiagnosticReadParity(t, cache, valid)
			assertDiagnosticReadParity(t, cache, test.mutate(valid))
			if len(cache.values) != 1 || cache.payloadBytes != len(valid.payload) {
				t.Fatal("corrupt row changed the successful decode cache")
			}
		})
	}
	for _, payload := range []string{``, `[`, `{"broken":}`, `null true`, `[] garbage`, `1 2`} {
		t.Run("decode "+payload, func(t *testing.T) {
			cache := &nodeDiagnosticReadCache{}
			input := diagnosticReadPayload(payload)
			assertDiagnosticReadParity(t, cache, input)
			assertDiagnosticReadParity(t, cache, input)
			if len(cache.values) != 0 || cache.payloadBytes != 0 {
				t.Fatal("failed decoding was cached")
			}
		})
	}
}

// TestNodeDiagnosticReadCacheEntryBound falls back without evicting existing templates.
func TestNodeDiagnosticReadCacheEntryBound(t *testing.T) {
	cache := &nodeDiagnosticReadCache{}
	bytesRetained := 0
	for index := 0; index < nodeDiagnosticReadEntries+2; index++ {
		input := diagnosticReadPayload(strconv.Itoa(index))
		assertDiagnosticReadParity(t, cache, input)
		if index < nodeDiagnosticReadEntries {
			bytesRetained += len(input.payload)
		}
	}
	if len(cache.values) != nodeDiagnosticReadEntries || cache.payloadBytes != bytesRetained {
		t.Fatalf("entry bound retained %d/%d, want %d/%d", len(cache.values), cache.payloadBytes, nodeDiagnosticReadEntries, bytesRetained)
	}
	first := diagnosticReadPayload(`0`)
	identity := nodeDiagnosticIdentity{scopeID: first.scopeID, digest: sha256.Sum256(first.payload)}
	if _, present := cache.values[identity]; !present {
		t.Fatal("entry bound evicted the first successful template")
	}
	assertDiagnosticReadParity(t, cache, first)
}

// TestNodeDiagnosticReadCacheByteBound checks the exact budget and oversized fallback.
func TestNodeDiagnosticReadCacheByteBound(t *testing.T) {
	for _, extra := range []int{0, 1} {
		t.Run(strconv.Itoa(extra), func(t *testing.T) {
			cache := &nodeDiagnosticReadCache{}
			payload := `"` + strings.Repeat("x", nodeDiagnosticReadBytes-2+extra) + `"`
			input := diagnosticReadPayload(payload)
			assertDiagnosticReadParity(t, cache, input)
			assertDiagnosticReadParity(t, cache, input)
			if extra == 0 && (len(cache.values) != 1 || cache.payloadBytes != nodeDiagnosticReadBytes) {
				t.Fatalf("exact budget retained %d/%d", len(cache.values), cache.payloadBytes)
			}
			if extra != 0 && (len(cache.values) != 0 || cache.payloadBytes != 0) {
				t.Fatal("oversized template was retained")
			}
			assertDiagnosticReadParity(t, cache, diagnosticReadPayload(`0`))
			if cache.payloadBytes > nodeDiagnosticReadBytes || len(cache.values) > nodeDiagnosticReadEntries {
				t.Fatal("fallback exceeded the cache bounds")
			}
		})
	}
}

// diagnosticReadBenchmarkPayload models repeated complete diagnostic records.
func diagnosticReadBenchmarkPayload(t testing.TB) diagnosticReadInput {
	t.Helper()
	records := make([]any, 96)
	for index := range records {
		symbol := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Handle" + strconv.Itoa(index), FilePath: "controllers/handler.go", StartLine: index + 1, StartCol: 1, ScopeID: "scope-benchmark", IsResolved: true}.ToNodeID()
		records[index] = map[string]any{
			"stage": "value_flow", "code": "external_return_incomplete", "symbol": symbol,
			"file": "controllers/handler.go", "line": index + 1, "count": index%7 + 1,
			"message": "External return fields require additional binding evidence for the request handler.",
			"details": map[string]any{"receiver": "request", "field": "Payload", "count": json.Number("9007199254740993"), "arg_names": []string{"body", "options"}},
		}
	}
	payload, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	return diagnosticReadPayload(string(payload))
}

// BenchmarkNodeDiagnosticReadRestore compares full repeated-row restoration costs.
func BenchmarkNodeDiagnosticReadRestore(b *testing.B) {
	input := diagnosticReadBenchmarkPayload(b)
	for _, cached := range []bool{false, true} {
		name := "uncached"
		if cached {
			name = "cached"
		}
		b.Run(name, func(b *testing.B) { benchmarkDiagnosticReadRestore(b, input, cached) })
	}
}

// benchmarkDiagnosticReadRestore includes unchanged hashing and independent normalization.
func benchmarkDiagnosticReadRestore(b *testing.B, input diagnosticReadInput, cached bool) {
	var cache *nodeDiagnosticReadCache
	if cached {
		cache = &nodeDiagnosticReadCache{}
	}
	assertDiagnosticReadParity(b, cache, input)
	b.ReportAllocs()
	b.SetBytes(int64(len(input.payload)))
	b.ResetTimer()
	for index := 0; index < b.N; index++ {
		if _, err := restoreNodeDiagnosticMetaWithCache(input.meta, input.digest, input.payload, input.scopeID, cache); err != nil {
			b.Fatal(err)
		}
	}
}
