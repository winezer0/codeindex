package graph_store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type diagnosticProjectionFallbackReader struct {
	nodes []*basetypes.Node
}

func (r diagnosticProjectionFallbackReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	return r.nodes, nil
}

func (r diagnosticProjectionFallbackReader) GetNodeContext(_ context.Context, id string) (*basetypes.Node, error) {
	for _, node := range r.nodes {
		if node != nil && node.ID == id {
			return node, nil
		}
	}
	return nil, nil
}

func (r diagnosticProjectionFallbackReader) GetNodesByIDsContext(_ context.Context, ids []string) (map[string]*basetypes.Node, error) {
	wanted := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		wanted[id] = struct{}{}
	}
	result := make(map[string]*basetypes.Node, len(ids))
	for _, node := range r.nodes {
		if node == nil {
			continue
		}
		if _, ok := wanted[node.ID]; ok {
			result[node.ID] = node
		}
	}
	return result, nil
}

func (diagnosticProjectionFallbackReader) AllEdgesContext(context.Context) ([]*basetypes.Edge, error) {
	return nil, nil
}

func (r diagnosticProjectionFallbackReader) NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error) {
	return r.nodes, nil
}

func (r diagnosticProjectionFallbackReader) QueryNodesContext(context.Context, graph_store.NodeQuery) ([]*basetypes.Node, error) {
	return r.nodes, nil
}

func TestValueFlowDiagnosticProjectionFallbackCopiesNodesAndKeepsOtherMetadata(t *testing.T) {
	diagnostic := []any{map[string]any{"stage": "value_flow", "detail": "large payload"}}
	original := &basetypes.Node{
		ID: "function:project/pkg.Run", Kind: basetypes.KindFunction, Name: "Run",
		Meta: map[string]any{
			basetypes.MetaValueFlowDiagnostics: diagnostic,
			basetypes.MetaDoc:                  "function documentation",
			basetypes.MetaComplexity:           4,
		},
	}
	reader := diagnosticProjectionFallbackReader{nodes: []*basetypes.Node{original}}

	all, err := graph_store.ReadAllNodesWithoutValueFlowDiagnosticsStrict(t.Context(), reader)
	require.NoError(t, err)
	byKindSequence, err := graph_store.ReadNodesByKindWithoutValueFlowDiagnosticsStrict(t.Context(), reader, basetypes.KindFunction)
	require.NoError(t, err)
	byKind := slices.Collect(byKindSequence)
	byQuery, err := graph_store.ReadNodesByQueryWithoutValueFlowDiagnosticsStrict(t.Context(), reader, graph_store.NodeQuery{Kinds: []string{string(basetypes.KindFunction)}})
	require.NoError(t, err)
	byIDs, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(t.Context(), reader, []string{original.ID})
	require.NoError(t, err)

	for _, nodes := range [][]*basetypes.Node{all, byKind, byQuery} {
		require.Len(t, nodes, 1)
		require.NotSame(t, original, nodes[0])
		require.NotContains(t, nodes[0].Meta, basetypes.MetaValueFlowDiagnostics)
		require.Equal(t, "function documentation", nodes[0].Meta[basetypes.MetaDoc])
		require.Equal(t, 4, nodes[0].Meta[basetypes.MetaComplexity])
		nodes[0].Meta[basetypes.MetaDoc] = "projection mutation"
		require.Equal(t, "function documentation", original.Meta[basetypes.MetaDoc], "projection metadata must be detached")
	}
	require.Contains(t, byIDs, original.ID)
	require.NotContains(t, byIDs[original.ID].Meta, basetypes.MetaValueFlowDiagnostics)
	require.Equal(t, diagnostic, original.Meta[basetypes.MetaValueFlowDiagnostics], "projection must not mutate the full graph read")
}
