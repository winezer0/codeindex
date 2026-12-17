package graph_sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestValueFlowDiagnosticProjectionSkipsSidecarAndPreservesFullReads(t *testing.T) {
	store := diagnosticTestStore(t)
	diagnostics := diagnosticSetFixture("projection")
	inserted := auditDiagnosticCacheNodes(t, store, 2, diagnostics)

	all, err := store.AllNodesWithoutValueFlowDiagnosticsContext(t.Context())
	require.NoError(t, err)
	byKind, err := store.NodesByKindWithoutValueFlowDiagnosticsContext(t.Context(), basetypes.KindFunction)
	require.NoError(t, err)
	byQuery, err := store.QueryNodesWithoutValueFlowDiagnosticsContext(t.Context(), graph_store.NodeQuery{Names: []string{inserted[0].Name}})
	require.NoError(t, err)
	byIDs, err := store.GetNodesByIDsWithoutValueFlowDiagnosticsContext(t.Context(), []string{inserted[0].ID})
	require.NoError(t, err)

	for _, nodes := range [][]*basetypes.Node{all, byKind} {
		require.Len(t, nodes, 2)
		for _, node := range nodes {
			require.NotContains(t, node.Meta, basetypes.MetaValueFlowDiagnostics)
			require.Equal(t, "Diagnostic audit fixture.", node.Meta[basetypes.MetaDoc])
			require.Equal(t, "Run(first, second)", node.Meta[basetypes.MetaSignature])
			require.Equal(t, basetypes.VisibilityPublic, node.Meta[basetypes.MetaVisibility])
			require.Equal(t, inserted[0].ScopeID, node.ScopeID)
		}
	}
	require.Len(t, byQuery, 1)
	require.NotContains(t, byQuery[0].Meta, basetypes.MetaValueFlowDiagnostics)
	require.Equal(t, inserted[0].ID, byQuery[0].ID)
	require.Contains(t, byIDs, inserted[0].ID)
	require.NotContains(t, byIDs[inserted[0].ID].Meta, basetypes.MetaValueFlowDiagnostics)

	full, err := store.AllNodesContext(t.Context())
	require.NoError(t, err)
	require.Len(t, full, 2)
	for _, node := range full {
		require.NotEmpty(t, node.Meta[basetypes.MetaValueFlowDiagnostics])
	}
	require.NotNil(t, inserted[0].Meta[basetypes.MetaValueFlowDiagnostics], "projection must not mutate source nodes")

	err = store.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		projection, ok := reader.(graph_store.ContextNodeValueFlowProjectionReader)
		require.True(t, ok, "read-session readers must preserve the optimized projection capability")
		sessionNodes, readErr := projection.AllNodesWithoutValueFlowDiagnosticsContext(t.Context())
		require.NoError(t, readErr)
		require.Len(t, sessionNodes, 2)
		for _, node := range sessionNodes {
			require.NotContains(t, node.Meta, basetypes.MetaValueFlowDiagnostics)
		}
		return nil
	})
	require.NoError(t, err)
}
