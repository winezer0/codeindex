package graph_sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// newNodeDiagnosticWriterTest creates an isolated transaction for the storage codec.
func newNodeDiagnosticWriterTest(t *testing.T) (*sql.Tx, *nodeWriteStatements) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(`CREATE TABLE node_diagnostic_sets(scope_id TEXT NOT NULL, digest BLOB NOT NULL, payload BLOB NOT NULL, PRIMARY KEY(scope_id, digest))`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
			t.Error(err)
		}
	})
	node, err := tx.Prepare(`SELECT 1`)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := node.Close(); err != nil {
			t.Error(err)
		}
	})
	writer, err := prepareNodeWriteStatements(context.Background(), tx, node)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	return tx, writer
}

// TestNodeDiagnosticCodecRoundTrip matches the existing inline metadata decoder.
func TestNodeDiagnosticCodecRoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		value any
	}{
		{name: "null", value: nil},
		{name: "empty_array", value: []any{}},
		{name: "wrong_scalar", value: "corrupt diagnostics remain visible"},
		{name: "boolean", value: false},
		{name: "exact_integer", value: int64(9007199254740993)},
		{name: "ordered_duplicates", value: []any{
			map[string]any{"code": "gap-b", "line": 9, "column": 3},
			map[string]any{"code": "gap-a", "line": 2, "column": 7},
			map[string]any{"code": "gap-b", "line": 9, "column": 3},
		}},
		{name: "nested_object", value: map[string]any{"count": int64(9007199254740993), "methods": []any{"A", nil, 7, "B"}}},
		{name: "typed_diagnostics", value: []basetypes.StageDiagnostic{{Code: basetypes.GapValueDefinitionMissing, FilePath: "a.go", Line: 7, Column: 3}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, writer := newNodeDiagnosticWriterTest(t)
			meta := map[string]any{basetypes.MetaValueFlowDiagnostics: tc.value, basetypes.MetaComplexity: 7, "extra": "kept"}
			inline, err := encodeMeta(meta)
			if err != nil {
				t.Fatal(err)
			}
			want, err := decodeMeta(inline)
			if err != nil {
				t.Fatal(err)
			}
			blob, digest, err := writer.encodeMeta(context.Background(), "scope-a", "node-a", meta)
			if err != nil {
				t.Fatal(err)
			}
			after, err := encodeMeta(meta)
			if err != nil || !bytes.Equal(after, inline) {
				t.Fatalf("encoding changed caller metadata: %q, %v; want %q", after, err, inline)
			}
			base, err := decodeMeta(blob)
			if err != nil {
				t.Fatal(err)
			}
			if _, present := base[basetypes.MetaValueFlowDiagnostics]; present {
				t.Fatal("diagnostics remain in the node metadata blob")
			}
			var payload []byte
			if err := tx.QueryRow(`SELECT payload FROM node_diagnostic_sets WHERE scope_id = ? AND digest = ?`, "scope-a", digest).Scan(&payload); err != nil {
				t.Fatal(err)
			}
			got, err := restoreNodeDiagnosticMeta(base, digest, payload)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("restored metadata = %#v, %v; want %#v", got, err, want)
			}
			if _, present := base[basetypes.MetaValueFlowDiagnostics]; present {
				t.Fatal("restoration changed the caller metadata map")
			}
		})
	}
}

// TestNodeDiagnosticCodecAbsent retains nil blobs and metadata without diagnostics.
func TestNodeDiagnosticCodecAbsent(t *testing.T) {
	for name, meta := range map[string]map[string]any{"nil": nil, "empty": {}, "ordinary": {"extra": 3}} {
		t.Run(name, func(t *testing.T) {
			tx, writer := newNodeDiagnosticWriterTest(t)
			want, err := encodeMeta(meta)
			if err != nil {
				t.Fatal(err)
			}
			blob, digest, err := writer.encodeMeta(context.Background(), "scope-a", "node-a", meta)
			if err != nil || !bytes.Equal(blob, want) || digest != nil {
				t.Fatalf("encode without diagnostics = %q, %x, %v; want %q, nil, nil", blob, digest, err, want)
			}
			var count int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM node_diagnostic_sets`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("unexpected diagnostic storage: count=%d, err=%v", count, err)
			}
			got, err := restoreNodeDiagnosticMeta(meta, nil, nil)
			if err != nil || !reflect.DeepEqual(got, meta) {
				t.Fatalf("restore without diagnostics = %#v, %v; want %#v", got, err, meta)
			}
		})
	}
}

// TestNodeDiagnosticCodecScopeAndOrder keeps identical sets local and ordered sets distinct.
func TestNodeDiagnosticCodecScopeAndOrder(t *testing.T) {
	tx, writer := newNodeDiagnosticWriterTest(t)
	first := map[string]any{basetypes.MetaValueFlowDiagnostics: []any{"b", "a", "b"}}
	second := map[string]any{basetypes.MetaValueFlowDiagnostics: []any{"a", "b", "b"}}
	_, left, err := writer.encodeMeta(context.Background(), "scope-a", "node-a", first)
	if err != nil {
		t.Fatal(err)
	}
	_, duplicate, err := writer.encodeMeta(context.Background(), "scope-a", "node-b", first)
	if err != nil || !bytes.Equal(left, duplicate) {
		t.Fatalf("identical payload changed digest: %x, %v; want %x", duplicate, err, left)
	}
	_, otherScope, err := writer.encodeMeta(context.Background(), "scope-b", "node-c", first)
	if err != nil || !bytes.Equal(left, otherScope) {
		t.Fatalf("same payload changed digest across scopes: %x, %v; want %x", otherScope, err, left)
	}
	_, ordered, err := writer.encodeMeta(context.Background(), "scope-a", "node-d", second)
	if err != nil || bytes.Equal(left, ordered) {
		t.Fatalf("reordered payload reused digest: %x, %v", ordered, err)
	}
	var count int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM node_diagnostic_sets`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("scope-local payload rows = %d, %v; want 3", count, err)
	}
}

// TestNodeDiagnosticCodecCacheBound limits retained identities within one transaction.
func TestNodeDiagnosticCodecCacheBound(t *testing.T) {
	_, writer := newNodeDiagnosticWriterTest(t)
	for i := 0; i < nodeDiagnosticSeenLimit+2; i++ {
		meta := map[string]any{basetypes.MetaValueFlowDiagnostics: i}
		if _, _, err := writer.encodeMeta(context.Background(), "scope-a", fmt.Sprintf("node-%04d", i), meta); err != nil {
			t.Fatal(err)
		}
	}
	if len(writer.seen) != nodeDiagnosticSeenLimit {
		t.Fatalf("retained payload identities = %d; want %d", len(writer.seen), nodeDiagnosticSeenLimit)
	}
}

// TestNodeDiagnosticCodecCacheResetsAfterRewrite models collection after node replacement.
func TestNodeDiagnosticCodecCacheResetsAfterRewrite(t *testing.T) {
	cases := []struct {
		name      string
		ids       []string
		values    []string
		collectAt int
	}{
		{name: "earlier_node_rewrite", ids: []string{"a", "b", "a", "c"}, values: []string{"x", "y", "z", "x"}, collectAt: 2},
		{name: "same_node_rewrite", ids: []string{"a", "a", "a"}, values: []string{"x", "y", "x"}, collectAt: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, writer := newNodeDiagnosticWriterTest(t)
			var original []byte
			for i, value := range tc.values {
				meta := map[string]any{basetypes.MetaValueFlowDiagnostics: value}
				_, digest, err := writer.encodeMeta(context.Background(), "scope-a", tc.ids[i], meta)
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					original = append([]byte(nil), digest...)
				}
				if i == tc.collectAt {
					if _, err := tx.Exec(`DELETE FROM node_diagnostic_sets WHERE scope_id = ? AND digest = ?`, "scope-a", original); err != nil {
						t.Fatal(err)
					}
				}
			}
			var payload []byte
			if err := tx.QueryRow(`SELECT payload FROM node_diagnostic_sets WHERE scope_id = ? AND digest = ?`, "scope-a", original).Scan(&payload); err != nil || string(payload) != `"x"` {
				t.Fatalf("collected payload was not reinserted: %q, %v", payload, err)
			}
		})
	}
}

// TestNodeDiagnosticCodecErrors leaves the input and diagnostic table untouched on encoding errors.
func TestNodeDiagnosticCodecErrors(t *testing.T) {
	for name, meta := range map[string]map[string]any{
		"invalid_diagnostics": {basetypes.MetaValueFlowDiagnostics: make(chan int)},
		"invalid_remaining":   {basetypes.MetaValueFlowDiagnostics: []any{"x"}, "invalid": make(chan int)},
	} {
		t.Run(name, func(t *testing.T) {
			tx, writer := newNodeDiagnosticWriterTest(t)
			if _, _, err := writer.encodeMeta(context.Background(), "scope-a", "node-a", meta); err == nil {
				t.Fatal("unsupported metadata was accepted")
			}
			var count int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM node_diagnostic_sets`).Scan(&count); err != nil || count != 0 {
				t.Fatalf("failed encode wrote payloads: count=%d, err=%v", count, err)
			}
		})
	}
	_, writer := newNodeDiagnosticWriterTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := writer.encodeMeta(ctx, "scope-a", "node-a", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled encode = %v; want context.Canceled", err)
	}
	if _, _, err := writer.encodeMeta(nil, "scope-a", "node-a", nil); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatalf("nil context encode = %v; want ErrNilContext", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := writer.encodeMeta(context.Background(), "scope-a", "node-a", map[string]any{basetypes.MetaValueFlowDiagnostics: "x"}); err == nil {
		t.Fatal("closed diagnostic statement was accepted")
	}
	var one int
	if err := writer.node.QueryRow().Scan(&one); err != nil || one != 1 {
		t.Fatalf("Close released borrowed node statement: %d, %v", one, err)
	}
}

// TestRestoreNodeDiagnosticMetaRejectsCorruption exposes invalid references and payloads.
func TestRestoreNodeDiagnosticMetaRejectsCorruption(t *testing.T) {
	valid := []byte(`[]`)
	validSum := sha256.Sum256(valid)
	cases := []struct {
		name    string
		meta    map[string]any
		digest  []byte
		payload []byte
		want    string
	}{
		{name: "missing_hash", payload: valid, want: nodeDiagnosticMissingHash},
		{name: "missing_payload", digest: validSum[:], want: nodeDiagnosticMissingData},
		{name: "empty_hash", digest: []byte{}, payload: valid, want: nodeDiagnosticHashSize},
		{name: "empty_hash_without_payload", digest: []byte{}, want: nodeDiagnosticHashSize},
		{name: "short_hash", digest: []byte{1}, payload: valid, want: nodeDiagnosticHashSize},
		{name: "mismatch", digest: validSum[:], payload: []byte(`null`), want: nodeDiagnosticHashMismatch},
		{name: "duplicate_inline", meta: map[string]any{basetypes.MetaValueFlowDiagnostics: nil}, digest: validSum[:], payload: valid, want: nodeDiagnosticDuplicate},
		{name: "malformed", payload: []byte(`[`), want: "sqlite node diagnostics: decode payload: unexpected EOF"},
		{name: "two_values", payload: []byte(`[] null`), want: nodeDiagnosticExtraValue},
		{name: "trailing_garbage", payload: []byte(`[]x`), want: "sqlite node diagnostics: decode payload: invalid character 'x' looking for beginning of value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.digest == nil && tc.name != "missing_hash" {
				sum := sha256.Sum256(tc.payload)
				tc.digest = sum[:]
			}
			if _, err := restoreNodeDiagnosticMeta(tc.meta, tc.digest, tc.payload); err == nil || err.Error() != tc.want {
				t.Fatalf("restore error = %v; want %q", err, tc.want)
			}
		})
	}
}

// TestRestoreNodeDiagnosticMetaOwnership prevents mutable diagnostic sharing between reads.
func TestRestoreNodeDiagnosticMetaOwnership(t *testing.T) {
	payload := []byte(" [{\"count\":9007199254740993,\"items\":[1,{\"name\":\"original\"}]}] \n\t")
	sum := sha256.Sum256(payload)
	base := map[string]any{"ordinary": "kept"}
	first, err := restoreNodeDiagnosticMeta(base, sum[:], payload)
	if err != nil {
		t.Fatal(err)
	}
	second, err := restoreNodeDiagnosticMeta(base, sum[:], payload)
	if err != nil {
		t.Fatal(err)
	}
	items := first[basetypes.MetaValueFlowDiagnostics].([]any)
	entry := items[0].(map[string]any)
	if entry["count"] != int(9007199254740993) {
		t.Fatalf("exact integer changed: %#v", entry["count"])
	}
	entry["items"].([]any)[1].(map[string]any)["name"] = "changed"
	entry["count"] = 7
	first["ordinary"] = "changed"
	third, err := restoreNodeDiagnosticMeta(base, sum[:], payload)
	if err != nil || !reflect.DeepEqual(second, third) || base["ordinary"] != "kept" {
		t.Fatalf("diagnostics shared mutable data: second=%#v third=%#v base=%#v err=%v", second, third, base, err)
	}
}
