package traverse

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type gapCountingReader struct {
	graph_store.ContextQueryReader
	requested [][]string
	err       error
}

// GetNodesByIDsContext records actual diagnostic reads and preserves backend failures.
func (reader *gapCountingReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	reader.requested = append(reader.requested, append([]string(nil), ids...))
	if reader.err != nil {
		return nil, reader.err
	}
	return reader.ContextQueryReader.GetNodesByIDsContext(ctx, ids)
}

// TestValueFlowGapCacheBounds reuses empty and nonempty diagnostics without crossing the node budget.
func TestValueFlowGapCacheBounds(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "a", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{basetypes.GapValueBindingBudget}}}))
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "b"}))
	reader := &gapCountingReader{ContextQueryReader: graph}
	engine := &Engine{view: newContextGraphView(reader)}
	ctx := withValueFlowGapCache(t.Context(), 2)
	first, err := engine.valueFlowCompletenessGaps(ctx, []string{"a", "b", "a"})
	require.NoError(t, err)
	require.Len(t, first, 1)
	require.Equal(t, basetypes.GapValueBindingBudget, first[0].Code)
	second, err := engine.valueFlowCompletenessGaps(ctx, []string{"a", "b", "missing"})
	require.NoError(t, err)
	require.Equal(t, first, second)
	_, err = engine.valueFlowCompletenessGaps(ctx, []string{"missing"})
	require.NoError(t, err)
	require.Equal(t, [][]string{{"a", "b"}, {"missing"}, {"missing"}}, reader.requested)
	require.Len(t, ctx.Value(valueFlowGapCacheKey{}).(*valueFlowGapCache).entries, 2)
}

// TestValueFlowGapCacheErrors keeps cancellation, malformed diagnostics and backend failures visible.
func TestValueFlowGapCacheErrors(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "bad", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: "corrupt"}}))
	reader := &gapCountingReader{ContextQueryReader: graph}
	engine := &Engine{view: newContextGraphView(reader)}
	ctx := withValueFlowGapCache(t.Context(), 2)
	_, err := engine.valueFlowCompletenessGaps(ctx, []string{"missing"})
	require.NoError(t, err)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = engine.valueFlowCompletenessGaps(cancelled, []string{"missing"})
	require.ErrorIs(t, err, context.Canceled)
	_, err = engine.valueFlowCompletenessGaps(ctx, []string{"bad"})
	require.Error(t, err)
	reader.err = errors.New("backend failure")
	_, err = engine.valueFlowCompletenessGaps(ctx, []string{"uncached"})
	require.ErrorIs(t, err, reader.err)
}

// TestValueFlowGapCacheQueryIsolation observes new persisted diagnostics on the next query.
func TestValueFlowGapCacheQueryIsolation(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "source"}))
	engine := mustEngine(t, graph)
	request := QueryRequest{Starts: []string{"source"}, Policy: Policy{Profile: basetypes.FlowTaint}}
	first, err := engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	require.Empty(t, first.Gaps)
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "source", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{basetypes.GapValueDefinitionMissing}}}))
	second, err := engine.QueryContext(t.Context(), request)
	require.NoError(t, err)
	require.Len(t, second.Gaps, 1)
	require.Equal(t, basetypes.GapValueDefinitionMissing, second.Gaps[0].Code)
}

func TestValueFlowCompletenessGapsAreScopedToReachedRootBranch(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "access-owner", Meta: map[string]any{
		basetypes.MetaValueFlowGaps: []string{basetypes.GapValueDefinitionMissing},
	}}))
	engine := &Engine{view: newContextGraphView(graph)}
	states := []pathState{{
		root: "source-a", node: "access-owner", path: Path{Nodes: []string{"source-a", "access-owner"}},
	}}
	gaps, err := engine.valueFlowCompletenessGapsForStates(withValueFlowGapCache(t.Context(), 2), states)
	require.NoError(t, err)
	require.Len(t, gaps, 1)
	require.Equal(t, basetypes.GapValueDefinitionMissing, gaps[0].Code)
	require.Equal(t, analysiscontract.GapScopeRoot, gaps[0].Scope)
	require.Equal(t, "source-a", gaps[0].From)
	require.Equal(t, []string{"source-a", "access-owner"}, gaps[0].PrefixNodeIDs)
	require.Equal(t, "access-owner", gaps[0].BreakpointNodeID)
}

func TestValueFlowDiagnosticOnReachedNodeScopesGapToRootBranch(t *testing.T) {
	graph := graph_memory.New()
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, Symbol: "unrelated-owner", NodeID: "unrelated-local"}
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "local", Meta: map[string]any{
		basetypes.MetaValueFlowDiagnostics: []basetypes.StageDiagnostic{diagnostic},
	}}))
	engine := &Engine{view: newContextGraphView(graph)}
	state := pathState{root: "source", node: "local", path: Path{Nodes: []string{"source", "owner", "local"}}}
	gaps, err := engine.valueFlowCompletenessGapsForStates(withValueFlowGapCache(t.Context(), 1), []pathState{state})
	require.NoError(t, err)
	require.Len(t, gaps, 1)
	require.Equal(t, analysiscontract.GapScopeRoot, gaps[0].Scope)
	require.Equal(t, "source", gaps[0].From)
	require.Equal(t, state.path.Nodes, gaps[0].PrefixNodeIDs)
}
