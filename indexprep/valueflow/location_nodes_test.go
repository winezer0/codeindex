package valueflow

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// TestRetainOverlayLocationNodes keeps edge-free reference identities and loss diagnostics.
func TestRetainOverlayLocationNodes(t *testing.T) {
	input := []*basetypes.Node{nil,
		{ID: "ordinary"},
		{ID: "reference", Meta: map[string]any{basetypes.MetaValueAccess: basetypes.ValueAccessBind, basetypes.MetaMemoryLocation: "allocation"}},
		{ID: "gap", Meta: map[string]any{basetypes.MetaValueFlowGaps: []any{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget}}},
	}
	nodes := map[string]*basetypes.Node{}
	facts := &graphquery.EnrichedFactSet{}
	retainLocationNodes(input, nodes, facts)
	require.Equal(t, map[string]*basetypes.Node{"reference": input[2], "gap": input[3]}, nodes)
	require.Equal(t, []string{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget}, facts.GapCodes)
}

// TestScopedOverlayDiagnostic never promotes an owned loss into an unscoped global gap.
func TestScopedOverlayDiagnostic(t *testing.T) {
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, Symbol: "owner", NodeID: "read", FilePath: "unit.go", Line: 3, Column: 9}
	node := &basetypes.Node{ID: "owned", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{diagnostic.Code}, basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{diagnostic}}}
	nodes := map[string]*basetypes.Node{}
	facts := &graphquery.EnrichedFactSet{}
	retainLocationNodes([]*basetypes.Node{node}, nodes, facts)
	require.Equal(t, map[string]*basetypes.Node{"owned": node}, nodes)
	require.Empty(t, facts.GapCodes)
	got, err := basetypes.ValueFlowDiagnostics(nodes["owned"])
	require.NoError(t, err)
	require.Equal(t, []basetypes.StageDiagnostic{diagnostic}, got)
}
