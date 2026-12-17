package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestCompactValueFlowDiagnosticDetailsPreservesGapCodesAndRepositoryIsolation(t *testing.T) {
	graph := New()
	targetScope := registerMemoryTestScope(t, graph, "target")
	otherScope := registerMemoryTestScope(t, graph, "other")
	makeNode := func(label, id string, scopeID string, metadata map[string]any) *basetypes.Node {
		repository := memoryTestRepositoryScope(label)
		return canonicalMemoryTestNode(&basetypes.Node{
			ID: id, Kind: basetypes.KindFunction, Name: id, FilePath: id + ".go", Language: basetypes.LanguageGo,
			WorkspaceID: repository.WorkspaceID, RepoPrefix: repository.RepoPrefix, ProjectID: ".", ScopeID: scopeID, Meta: metadata,
		})
	}
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "target.go", Symbol: "handler", NodeID: "missing", Line: 7, Column: 3, Message: "verbose parser detail"}
	target := makeNode("target", "target-node", targetScope, map[string]any{
		basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{diagnostic},
		basetypes.MetaValueFlowGaps:        []string{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget},
		basetypes.MetaSignature:            "func handler()",
	})
	other := makeNode("other", "other-node", otherScope, map[string]any{
		basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{diagnostic},
		basetypes.MetaValueFlowGaps:        []string{basetypes.GapValueDefinitionMissing},
	})
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{target, other}, nil))
	oldPointer, err := graph.GetNodeContext(t.Context(), target.ID)
	require.NoError(t, err)
	beforeBytes := estimate.NodeBytes(oldPointer)
	beforeRepoBytes := graph.RepoMemoryEstimate("target").NodeBytes
	beforeRevision, err := graph.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)

	changed, err := graph.CompactValueFlowDiagnosticDetailsContext(t.Context(), memoryTestRepositoryScope("target"))
	require.NoError(t, err)
	require.Equal(t, 1, changed)
	// Replacing node values keeps pointers already handed to readers immutable.
	require.Contains(t, oldPointer.Meta, basetypes.MetaValueFlowDiagnostics)
	compacted, err := graph.GetNodeContext(t.Context(), target.ID)
	require.NoError(t, err)
	require.NotContains(t, compacted.Meta, basetypes.MetaValueFlowDiagnostics)
	require.Equal(t, []string{basetypes.GapValueDefinitionMissing, basetypes.GapValueBindingBudget}, basetypes.ValueFlowGapCodes(compacted))
	require.Equal(t, "func handler()", compacted.Meta[basetypes.MetaSignature])
	require.Less(t, estimate.NodeBytes(compacted), beforeBytes)
	retained, err := graph.GetNodeContext(t.Context(), other.ID)
	require.NoError(t, err)
	require.Contains(t, retained.Meta, basetypes.MetaValueFlowDiagnostics, "another repository's details must remain untouched")
	newRevision, err := graph.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, beforeRevision+1, newRevision)
	require.Less(t, graph.RepoMemoryEstimate("target").NodeBytes, beforeRepoBytes)

	changed, err = graph.CompactValueFlowDiagnosticDetailsContext(t.Context(), memoryTestRepositoryScope("target"))
	require.NoError(t, err)
	require.Zero(t, changed)
	revisionAfterNoop, err := graph.ProjectionRevisionContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, newRevision, revisionAfterNoop)
}

func TestCompactValueFlowDiagnosticDetailsValidatesContextAndScope(t *testing.T) {
	graph := New()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := graph.CompactValueFlowDiagnosticDetailsContext(cancelled, memoryTestRepositoryScope("target"))
	require.ErrorIs(t, err, context.Canceled)
	_, err = graph.CompactValueFlowDiagnosticDetailsContext(context.Background(), scope.RepositoryScope{})
	require.Error(t, err)
}
