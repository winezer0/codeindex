package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestOverlayNodeCompletenessPreservesBaseAndLocatedDiagnostics checks all primary query reads.
func TestOverlayNodeCompletenessPreservesBaseAndLocatedDiagnostics(t *testing.T) {
	base := graph_memory.New()
	baseNode := &basetypes.Node{ID: "source", Name: "source", Meta: map[string]any{"base": "kept"}}
	require.NoError(t, base.AddNodeContext(t.Context(), baseNode))
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "file.c", Line: 3, Column: 7}
	extra := &basetypes.Node{ID: "source", Name: "other", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{diagnostic}}}
	view, err := NewGraphViewWithFacts(base, EnrichedFactSet{Nodes: []*basetypes.Node{extra, extra}})
	require.NoError(t, err)
	reader := view.ContextReader()
	first, err := reader.GetNodeContext(t.Context(), "source")
	require.NoError(t, err)
	batch, err := reader.GetNodesByIDsContext(t.Context(), []string{"source"})
	require.NoError(t, err)
	all, err := reader.AllNodesContext(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 1)
	for _, node := range []*basetypes.Node{first, batch["source"], all[0]} {
		require.Equal(t, "source", node.Name)
		require.Equal(t, "kept", node.Meta["base"])
		got, err := basetypes.ValueFlowDiagnostics(node)
		require.NoError(t, err)
		require.Equal(t, []basetypes.StageDiagnostic{diagnostic}, got)
	}
	original, err := base.GetNodeContext(t.Context(), "source")
	require.NoError(t, err)
	require.Empty(t, basetypes.ValueFlowGapCodes(original))
	require.Empty(t, basetypes.ValueFlowGapCodes(extra))
}

// TestOverlayNodeCompletenessReportsCorruptMetadata prevents silent diagnostic loss.
func TestOverlayNodeCompletenessReportsCorruptMetadata(t *testing.T) {
	base := graph_memory.New()
	require.NoError(t, base.AddNodeContext(t.Context(), &basetypes.Node{ID: "source"}))
	view, err := NewGraphViewWithFacts(base, EnrichedFactSet{Nodes: []*basetypes.Node{{ID: "source", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: "invalid"}}}})
	require.NoError(t, err)
	_, err = view.ContextReader().GetNodeContext(t.Context(), "source")
	require.Error(t, err)
	_, err = view.ContextReader().GetNodesByIDsContext(t.Context(), []string{"source"})
	require.Error(t, err)
	_, err = view.ContextReader().AllNodesContext(t.Context())
	require.Error(t, err)
}

// TestOverlayKeepsUnlocatedCodesAlongsideLocatedDiagnostics prevents mixed evidence loss.
func TestOverlayKeepsUnlocatedCodesAlongsideLocatedDiagnostics(t *testing.T) {
	base := &basetypes.Node{ID: "source"}
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "file.c", Line: 3, Column: 7}
	require.NoError(t, basetypes.AddValueFlowDiagnostic(base, diagnostic))
	extra := &basetypes.Node{ID: "source", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{basetypes.GapValueBindingBudget}}}
	merged, err := mergeOverlayNode(base, extra)
	require.NoError(t, err)
	gaps, err := valueFlowNodeGaps(merged, merged.ID)
	require.NoError(t, err)
	require.Len(t, gaps, 2)
	require.Equal(t, basetypes.GapValueDefinitionMissing, gaps[0].Code)
	require.Equal(t, &diagnostic, gaps[0].Diagnostic)
	require.Equal(t, basetypes.GapValueBindingBudget, gaps[1].Code)
	require.Nil(t, gaps[1].Diagnostic)
}
