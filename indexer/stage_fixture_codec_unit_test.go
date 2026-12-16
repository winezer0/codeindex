package indexer

import (
	"bytes"
	"encoding/gob"
	"math"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestReplayWireRoundTrip preserves native metadata, raw text, empty containers and numeric widths.
func TestReplayWireRoundTrip(t *testing.T) {
	frozen, err := replayFreezeDiagnostics([]basetypes.StageDiagnostic{{Code: basetypes.GapValueDefinitionMissing, FilePath: string([]byte{0xff, 0xfe}), Line: 4, Count: 2}})
	require.NoError(t, err)
	sealedNode := &basetypes.Node{Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: frozen.Interface()}}
	values := []any{map[string]any{"raw": string([]byte{0xff, 0xfe}), "nil": nil, "nilStrings": []string(nil), "emptyStrings": []string{}, "nilMap": map[string]string(nil), "emptyMap": map[string]string{}, "nilPointer": (*basetypes.ArityRange)(nil), "range": basetypes.ArityPtr(basetypes.ExactArity(2)), "routes": []basetypes.RouteParticipant{}, "diagnostics": []basetypes.StageDiagnostic{}, "slots": []basetypes.TypeSlotFact{}, "width": int16(3), "float": math.Copysign(0, -1), "evidence": []basetypes.CandidateEvidence{{CandidateID: "target"}}, "nested": []any{map[string]any{"x": true}}}, []any(nil), []any{}, &basetypes.Node{Meta: map[string]any{"x": uint64(math.MaxUint64)}}}
	values = append(values, sealedNode)
	for _, value := range values {
		wire, err := replayEncodeValue(reflect.ValueOf(value), 0)
		require.NoError(t, err)
		var buffer bytes.Buffer
		require.NoError(t, gob.NewEncoder(&buffer).Encode(wire))
		var restored replayWireValue
		require.NoError(t, gob.NewDecoder(&buffer).Decode(&restored))
		got, err := replayDecodeValue(restored, reflect.TypeOf(value), replayWireTypes(), 0)
		require.NoError(t, err)
		require.Equal(t, value, got.Interface())
		wantHash, err := replayValueHash(value)
		require.NoError(t, err)
		gotHash, err := replayValueHash(got.Interface())
		require.NoError(t, err)
		require.Equal(t, wantHash, gotHash)
	}
}

// TestReplayWireRejectsInvalidTypes guards incompatible schemas and malformed scalar values.
func TestReplayWireRejectsInvalidTypes(t *testing.T) {
	for _, value := range []any{make(chan int), map[int]string{1: "x"}, struct{ private string }{"x"}} {
		_, err := replayEncodeValue(reflect.ValueOf(value), 0)
		require.Error(t, err)
	}
	cycle := map[string]any{}
	cycle["self"] = cycle
	_, err := replayEncodeValue(reflect.ValueOf(cycle), 0)
	require.Error(t, err)
	for _, test := range []struct {
		wire   replayWireValue
		target reflect.Type
	}{
		{replayWireValue{Type: "int8", Atom: "128"}, reflect.TypeOf(int8(0))},
		{replayWireValue{Type: "int", Nil: true}, reflect.TypeOf(int(0))},
		{replayWireValue{Type: "string"}, reflect.TypeOf(int(0))},
		{replayWireValue{Type: "interface {}", Children: []replayWireValue{{Type: "unknown"}}}, reflect.TypeOf((*any)(nil)).Elem()},
		{replayWireValue{Type: "*basetypes.Node"}, reflect.TypeOf((*basetypes.Node)(nil))},
		{replayWireValue{Type: "basetypes.Node"}, reflect.TypeOf(basetypes.Node{})},
	} {
		_, err := replayDecodeValue(test.wire, test.target, replayWireTypes(), 0)
		require.Error(t, err)
	}
}
