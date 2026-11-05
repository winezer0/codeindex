package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type creatorGraphReader struct {
	graph_store.ContextReader
	edges []*basetypes.Edge
	err   error
}

// GetOutEdgesContext supplies isolated creator inheritance facts and storage errors.
func (reader creatorGraphReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return reader.edges, reader.err
}

// TestCallableCreatorInheritance requires one actual invocation and detached result metadata.
func TestCallableCreatorInheritance(t *testing.T) {
	failure := errors.New("creator read failed")
	for _, test := range []struct {
		name   string
		change func(*basetypes.Edge, *basetypes.Edge, *creatorGraphReader)
		want   bool
		err    error
	}{
		{"actual invocation", func(result, call *basetypes.Edge, reader *creatorGraphReader) {}, true, nil},
		{"missing caller", func(result, call *basetypes.Edge, reader *creatorGraphReader) {
			delete(result.Meta, basetypes.MetaCallerCallable)
		}, false, nil},
		{"different callee", func(result, call *basetypes.Edge, reader *creatorGraphReader) { call.To = "other" }, false, nil},
		{"different site", func(result, call *basetypes.Edge, reader *creatorGraphReader) { call.SourceCol++ }, false, nil},
		{"not a call", func(result, call *basetypes.Edge, reader *creatorGraphReader) { call.Kind = basetypes.EdgeReferences }, false, nil},
		{"missing creator", func(result, call *basetypes.Edge, reader *creatorGraphReader) {
			delete(call.Meta, basetypes.MetaCallableCreatorCallSite)
		}, false, nil},
		{"storage error", func(result, call *basetypes.Edge, reader *creatorGraphReader) { reader.err = failure }, false, failure},
		{"competing creators", func(result, call *basetypes.Edge, reader *creatorGraphReader) {
			other := *call
			other.Meta = map[string]any{basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}
			creator := basetypes.CallableCreatorFromEdge(call)
			creator.CallSite = "other"
			creator.Apply(&other)
			reader.edges = append(reader.edges, &other)
		}, false, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			creator := basetypes.CallableCreator{Caller: "owner", Callee: "factory", CallSite: "create", Occurrence: "create:0"}
			call := &basetypes.Edge{Kind: basetypes.EdgeCalls, From: "owner", To: "closure", SourceFile: "flow.go", Line: 3, SourceCol: 2,
				Origin: basetypes.OriginASTResolved,
				Meta:   map[string]any{basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}}
			creator.Apply(call)
			result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "closure", SourceFile: "flow.go", Line: 3, SourceCol: 2,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "invoke", basetypes.MetaOccurrenceID: "invoke:0"}}
			reader := creatorGraphReader{edges: []*basetypes.Edge{call}}
			test.change(result, call, &reader)
			originalMeta := result.Meta
			err := inheritCallableCreator(t.Context(), reader, result, "closure")
			require.ErrorIs(t, err, test.err)
			require.Equal(t, test.want, basetypes.CallableCreatorFromEdge(result).Valid())
			_, changedOriginal := originalMeta[basetypes.MetaCallableCreatorCallSite]
			require.False(t, changedOriginal)
		})
	}
}
