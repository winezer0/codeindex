package graph_sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// encodeMetaFrozenH30 preserves the complete pre-H30 write path as an independent oracle.
func (w *nodeWriteStatements) encodeMetaFrozenH30(ctx context.Context, scopeID, nodeID string, meta map[string]any) (blob, digest []byte, err error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	// Within a strictly increasing ID window, previously written nodes cannot
	// be overwritten, so their diagnostic payloads remain referenced. Reset on
	// any repeated or decreasing ID because replacement may collect a payload.
	if nodeID <= w.lastNodeID {
		clear(w.seen)
	}
	w.lastNodeID = nodeID
	value, present := meta[basetypes.MetaValueFlowDiagnostics]
	if !present {
		blob, err = encodeMeta(meta)
		return blob, nil, err
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, nil, err
	}
	rest := make(map[string]any, len(meta)-1)
	for key, child := range meta {
		if key != basetypes.MetaValueFlowDiagnostics {
			rest[key] = child
		}
	}
	blob, err = encodeMeta(rest)
	if err != nil {
		return nil, nil, err
	}
	sum := sha256.Sum256(payload)
	identity := nodeDiagnosticIdentity{scopeID: scopeID, digest: sum}
	if _, present := w.seen[identity]; present {
		return blob, sum[:], nil
	}
	if _, err := w.diagnostics.ExecContext(ctx, scopeID, sum[:], payload); err != nil {
		return nil, nil, err
	}
	if len(w.seen) < nodeDiagnosticSeenLimit {
		w.seen[identity] = struct{}{}
	}
	return blob, sum[:], nil
}

type h30DiagnosticRow struct {
	scope           string
	digest, payload []byte
}

type h30DiagnosticPair struct {
	oldTx, newTx   *sql.Tx
	old, candidate *nodeWriteStatements
}

type h30MetaPair struct{ old, candidate map[string]any }

// h30NewDiagnosticPair opens independent databases for old and candidate writes.
func h30NewDiagnosticPair(t *testing.T) *h30DiagnosticPair {
	t.Helper()
	oldTx, old := newNodeDiagnosticWriterTest(t)
	newTx, candidate := newNodeDiagnosticWriterTest(t)
	return &h30DiagnosticPair{oldTx: oldTx, newTx: newTx, old: old, candidate: candidate}
}

// h30DiagnosticRows reads every persisted payload and digest without normalization.
func h30DiagnosticRows(t *testing.T, tx *sql.Tx) []h30DiagnosticRow {
	t.Helper()
	rows, err := tx.Query(`SELECT scope_id, digest, payload FROM node_diagnostic_sets ORDER BY scope_id, digest`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	var result []h30DiagnosticRow
	for rows.Next() {
		var row h30DiagnosticRow
		if err := rows.Scan(&row.scope, &row.digest, &row.payload); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

// h30ErrorIdentity compares the concrete error type and the complete error text.
func h30ErrorIdentity(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%T: %s", err, err.Error())
}

// compare executes complete encodes and compares returned values and database state.
func (p *h30DiagnosticPair) compare(t *testing.T, ctx context.Context, scope, id string, meta h30MetaPair) {
	t.Helper()
	oldBlob, oldDigest, oldErr := p.old.encodeMetaFrozenH30(ctx, scope, id, meta.old)
	blob, digest, err := p.candidate.encodeMeta(ctx, scope, id, meta.candidate)
	if !reflect.DeepEqual(blob, oldBlob) || !reflect.DeepEqual(digest, oldDigest) || h30ErrorIdentity(err) != h30ErrorIdentity(oldErr) {
		t.Fatalf("encode differs: blob=%q old=%q digest=%x old=%x error=%q old=%q", blob, oldBlob, digest, oldDigest, h30ErrorIdentity(err), h30ErrorIdentity(oldErr))
	}
	if p.candidate.lastNodeID != p.old.lastNodeID || !reflect.DeepEqual(p.candidate.seen, p.old.seen) {
		t.Fatalf("writer state differs: id=%q old=%q seen=%#v old=%#v", p.candidate.lastNodeID, p.old.lastNodeID, p.candidate.seen, p.old.seen)
	}
	got, want := h30DiagnosticRows(t, p.newTx), h30DiagnosticRows(t, p.oldTx)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted rows differ: got=%#v want=%#v", got, want)
	}
	if p.candidate.payloadBuffer.Len() != 0 || p.candidate.payloadBuffer.Cap() > nodeDiagnosticBufferLimit {
		t.Fatalf("scratch retained len=%d cap=%d", p.candidate.payloadBuffer.Len(), p.candidate.payloadBuffer.Cap())
	}
}

// h30DiagnosticMeta wraps a diagnostic value with independently persisted ordinary metadata.
func h30DiagnosticMeta(value any) map[string]any {
	return map[string]any{basetypes.MetaValueFlowDiagnostics: value, "unknown_extra": map[string]any{"html": "<keep>&", "number": json.Number("9007199254740993")}}
}

type h30MarshalValue struct {
	calls *int
	raw   string
	err   error
}

// MarshalJSON exposes invocation counts, custom bytes, and custom marshal errors.
func (v *h30MarshalValue) MarshalJSON() ([]byte, error) {
	if v.calls != nil {
		*v.calls++
	}
	return []byte(v.raw), v.err
}

// TestNodeDiagnosticBufferParityH30 compares every observable result across complete writes.
func TestNodeDiagnosticBufferParityH30(t *testing.T) {
	cases := []struct {
		name string
		meta func() map[string]any
	}{
		{"nil_meta", func() map[string]any { return nil }},
		{"empty_meta", func() map[string]any { return map[string]any{} }},
		{"no_diagnostic", func() map[string]any { return map[string]any{"ordinary": "<x>\u2028\u2029\n"} }},
		{"nil", func() map[string]any { return h30DiagnosticMeta(nil) }},
		{"typed_nil_slice", func() map[string]any { return h30DiagnosticMeta([]string(nil)) }},
		{"typed_nil_map", func() map[string]any { return h30DiagnosticMeta(map[string]string(nil)) }},
		{"typed_nil_marshaler", func() map[string]any { return h30DiagnosticMeta((*h30MarshalValue)(nil)) }},
		{"empty_array", func() map[string]any { return h30DiagnosticMeta([]any{}) }},
		{"empty_object", func() map[string]any { return h30DiagnosticMeta(map[string]any{}) }},
		{"html_unicode", func() map[string]any { return h30DiagnosticMeta("<script>&中文\u2028\u2029\n\xff") }},
		{"large_integer", func() map[string]any { return h30DiagnosticMeta(json.Number("9007199254740993")) }},
		{"raw_message", func() map[string]any {
			return h30DiagnosticMeta(json.RawMessage(" {\"x\": \"<>&\", \"array\": [null,true]} \n"))
		}},
		{"raw_newline", func() map[string]any { return h30DiagnosticMeta(json.RawMessage("\"line\\n\"\n")) }},
		{"invalid_raw", func() map[string]any { return h30DiagnosticMeta(json.RawMessage(`{"x":`)) }},
		{"invalid_number", func() map[string]any { return h30DiagnosticMeta(json.Number("00")) }},
		{"nan", func() map[string]any { return h30DiagnosticMeta(math.NaN()) }},
		{"infinity", func() map[string]any { return h30DiagnosticMeta(math.Inf(1)) }},
		{"unsupported", func() map[string]any { return h30DiagnosticMeta(make(chan int)) }},
		{"marshal_custom", func() map[string]any {
			return h30DiagnosticMeta(&h30MarshalValue{raw: " {\"html\":\"<x>\",\"n\":9007199254740993} \n"})
		}},
		{"marshal_error", func() map[string]any {
			return h30DiagnosticMeta(&h30MarshalValue{err: errors.New("H30 custom marshal failure")})
		}},
		{"marshal_bad_json", func() map[string]any { return h30DiagnosticMeta(&h30MarshalValue{raw: `[] null`}) }},
		{"invalid_rest", func() map[string]any {
			meta := h30DiagnosticMeta([]any{"valid"})
			meta["invalid"] = func() {}
			return meta
		}},
		{"invalid_rest_without_diagnostic", func() map[string]any { return map[string]any{"invalid": math.NaN()} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pair := h30NewDiagnosticPair(t)
			meta := h30MetaPair{old: tc.meta(), candidate: tc.meta()}
			for _, step := range []struct{ scope, id string }{{"scope-a", "003"}, {"scope-a", "004"}, {"scope-b", "005"}, {"scope-a", "005"}, {"scope-a", "002"}} {
				pair.compare(t, context.Background(), step.scope, step.id, meta)
			}
		})
	}
}

// TestNodeDiagnosticBufferFailureRecoveryH30 checks context and SQL failures without lost state.
func TestNodeDiagnosticBufferFailureRecoveryH30(t *testing.T) {
	for _, name := range []string{"nil_context", "canceled", "statement_closed"} {
		t.Run(name, func(t *testing.T) {
			pair := h30NewDiagnosticPair(t)
			meta := h30MetaPair{old: h30DiagnosticMeta("first"), candidate: h30DiagnosticMeta("first")}
			pair.compare(t, context.Background(), "scope", "001", meta)
			ctx := context.Background()
			switch name {
			case "nil_context":
				ctx = nil
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "statement_closed":
				if err := pair.old.Close(); err != nil {
					t.Fatal(err)
				}
				if err := pair.candidate.Close(); err != nil {
					t.Fatal(err)
				}
			}
			meta = h30MetaPair{old: h30DiagnosticMeta("new payload"), candidate: h30DiagnosticMeta("new payload")}
			pair.compare(t, ctx, "scope", "002", meta)
			if name == "statement_closed" {
				var err error
				pair.old.diagnostics, err = pair.oldTx.Prepare(insertNodeDiagnosticSetSQL)
				if err != nil {
					t.Fatal(err)
				}
				pair.candidate.diagnostics, err = pair.newTx.Prepare(insertNodeDiagnosticSetSQL)
				if err != nil {
					t.Fatal(err)
				}
			}
			pair.compare(t, context.Background(), "scope", "003", meta)
		})
	}
}

// TestNodeDiagnosticBufferMarshalEffectsH30 requires one marshal on every call, including cache hits.
func TestNodeDiagnosticBufferMarshalEffectsH30(t *testing.T) {
	pair := h30NewDiagnosticPair(t)
	oldCalls, calls := 0, 0
	oldValue := &h30MarshalValue{calls: &oldCalls, raw: `[{"value":"initial"}]`}
	value := &h30MarshalValue{calls: &calls, raw: oldValue.raw}
	meta := h30MetaPair{old: h30DiagnosticMeta(oldValue), candidate: h30DiagnosticMeta(value)}
	for index, id := range []string{"001", "002", "003"} {
		pair.compare(t, context.Background(), "scope", id, meta)
		if calls != index+1 || oldCalls != index+1 {
			t.Fatalf("marshal calls=%d old=%d want=%d", calls, oldCalls, index+1)
		}
	}
	oldValue.raw, value.raw = `[{"value":"changed"}]`, `[{"value":"changed"}]`
	pair.compare(t, context.Background(), "scope", "004", meta)
	if calls != 4 || oldCalls != 4 {
		t.Fatalf("mutable marshal calls=%d old=%d", calls, oldCalls)
	}
	meta.old["invalid"], meta.candidate["invalid"] = make(chan int), make(chan int)
	pair.compare(t, context.Background(), "scope", "005", meta)
	if calls != 5 || oldCalls != 5 {
		t.Fatalf("failed rest marshal calls=%d old=%d", calls, oldCalls)
	}
}

// TestNodeDiagnosticBufferMutableOwnershipH30 checks persistence and returned digests survive reuse.
func TestNodeDiagnosticBufferMutableOwnershipH30(t *testing.T) {
	pair := h30NewDiagnosticPair(t)
	oldValue, value := []any{map[string]any{"message": "original"}}, []any{map[string]any{"message": "original"}}
	meta := h30MetaPair{old: h30DiagnosticMeta(oldValue), candidate: h30DiagnosticMeta(value)}
	pair.compare(t, context.Background(), "scope", "001", meta)
	firstRows := h30DiagnosticRows(t, pair.newTx)
	_, retained, err := pair.candidate.encodeMeta(context.Background(), "scope", "001a", meta.candidate)
	if err != nil {
		t.Fatal(err)
	}
	_, oldRetained, oldErr := pair.old.encodeMetaFrozenH30(context.Background(), "scope", "001a", meta.old)
	if oldErr != nil {
		t.Fatal(oldErr)
	}
	oldValue[0].(map[string]any)["message"], value[0].(map[string]any)["message"] = "changed", "changed"
	pair.compare(t, context.Background(), "scope", "002", meta)
	if !bytes.Equal(retained, oldRetained) {
		t.Fatalf("returned digest was overwritten: got=%x want=%x", retained, oldRetained)
	}
	rows := h30DiagnosticRows(t, pair.newTx)
	var original *h30DiagnosticRow
	for index := range rows {
		if bytes.Equal(rows[index].digest, firstRows[0].digest) {
			original = &rows[index]
		}
	}
	if original == nil || !reflect.DeepEqual(*original, firstRows[0]) {
		t.Fatalf("persisted payload changed: first=%#v rows=%#v", firstRows, rows)
	}
	if value[0].(map[string]any)["message"] != "changed" || meta.candidate["unknown_extra"].(map[string]any)["html"] != "<keep>&" {
		t.Fatalf("caller metadata changed: %#v", meta.candidate)
	}
}

// TestNodeDiagnosticBufferReleaseH30 bounds scratch after large success and both error paths.
func TestNodeDiagnosticBufferReleaseH30(t *testing.T) {
	large := strings.Repeat("<large>&", nodeDiagnosticBufferLimit/7+1)
	for _, name := range []string{"success", "rest_error", "sql_error", "marshal_error"} {
		t.Run(name, func(t *testing.T) {
			pair := h30NewDiagnosticPair(t)
			meta := h30MetaPair{old: h30DiagnosticMeta(large), candidate: h30DiagnosticMeta(large)}
			switch name {
			case "rest_error":
				meta.old["invalid"], meta.candidate["invalid"] = make(chan int), make(chan int)
			case "sql_error":
				if err := pair.old.Close(); err != nil {
					t.Fatal(err)
				}
				if err := pair.candidate.Close(); err != nil {
					t.Fatal(err)
				}
			case "marshal_error":
				pair.candidate.payloadBuffer.Grow(nodeDiagnosticBufferLimit + 1)
				meta = h30MetaPair{old: h30DiagnosticMeta(math.NaN()), candidate: h30DiagnosticMeta(math.NaN())}
			}
			pair.compare(t, context.Background(), "scope", "001", meta)
			if pair.candidate.payloadBuffer.Cap() != 0 {
				t.Fatalf("oversize scratch retained capacity=%d", pair.candidate.payloadBuffer.Cap())
			}
			if name == "sql_error" {
				var err error
				pair.old.diagnostics, err = pair.oldTx.Prepare(insertNodeDiagnosticSetSQL)
				if err != nil {
					t.Fatal(err)
				}
				pair.candidate.diagnostics, err = pair.newTx.Prepare(insertNodeDiagnosticSetSQL)
				if err != nil {
					t.Fatal(err)
				}
			}
			pair.compare(t, context.Background(), "scope", "002", h30MetaPair{old: h30DiagnosticMeta("small"), candidate: h30DiagnosticMeta("small")})
			if pair.candidate.payloadBuffer.Cap() == 0 {
				t.Fatal("small scratch was not reusable")
			}
		})
	}
}

// FuzzNodeDiagnosticBufferH30 compares exact JSON bytes and errors for arbitrary raw input.
func FuzzNodeDiagnosticBufferH30(f *testing.F) {
	for _, raw := range []string{"null", "[]", "{}", " {\"html\":\"<>&\",\"n\":9007199254740993} \n", `"中文\u2028\n"`, "[", "", "[] null", "\xff"} {
		for mode := uint8(0); mode < 5; mode++ {
			f.Add([]byte(raw), mode)
		}
	}
	f.Fuzz(func(t *testing.T, raw []byte, mode uint8) {
		var value any
		switch mode % 5 {
		case 0:
			value = json.RawMessage(raw)
		case 1:
			value = map[string]any{"raw": json.RawMessage(raw), "extra": "<>&\u2028"}
		case 2:
			value = string(raw)
		case 3:
			value = []any{json.RawMessage(raw), nil, json.Number("9007199254740993")}
		case 4:
			value = raw
		}
		writer := &nodeWriteStatements{}
		want, oldErr := json.Marshal(value)
		got, err := writer.marshalDiagnosticPayload(value)
		if !reflect.DeepEqual(got, want) || h30ErrorIdentity(err) != h30ErrorIdentity(oldErr) {
			t.Fatalf("marshal differs: got=%q want=%q error=%q old=%q", got, want, h30ErrorIdentity(err), h30ErrorIdentity(oldErr))
		}
		writer.releaseDiagnosticPayload()
		if writer.payloadBuffer.Len() != 0 || writer.payloadBuffer.Cap() > nodeDiagnosticBufferLimit {
			t.Fatal("scratch retention exceeded its bound")
		}
	})
}
