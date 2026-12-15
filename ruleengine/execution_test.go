package ruleengine

import (
	"context"
	"errors"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type scanEnhancement struct {
	upgrade     func(context.Context) error
	requests    []enrichment.DiscoveredRequest
	legacyCalls int
}

type countingReadSessionSource struct {
	graph_store.ContextReadSessionProvider
	calls atomic.Int32
}

func (source *countingReadSessionSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	source.calls.Add(1)
	return source.ContextReadSessionProvider.WithContextReadSession(ctx, fn)
}

// UpgradeFullValueFlowWithBudget detects an unexpected duplicate discovery path.
func (enhancer *scanEnhancement) UpgradeFullValueFlowWithBudget(ctx context.Context, _ []enrichment.FullValueFlowCandidate, _ enrichment.FullValueFlowBudget) error {
	enhancer.legacyCalls++
	return enhancer.upgrade(ctx)
}

// UpgradeDiscovered records the exact prepared snapshot used for deterministic publication.
func (enhancer *scanEnhancement) UpgradeDiscovered(ctx context.Context, request enrichment.DiscoveredRequest) error {
	enhancer.requests = append(enhancer.requests, request)
	return enhancer.upgrade(ctx)
}

// TestScanConcurrentNativeRules preserves independent rule positions and one shared text scan.
func TestScanConcurrentNativeRules(t *testing.T) {
	for _, workers := range []int{0, 1, 3, 20} {
		t.Run(strconv.Itoa(workers), func(t *testing.T) {
			original, root, graph := scanSessionGraph(t, true)
			require.NoError(t, original.Close())
			source := &countingReadSessionSource{ContextReadSessionProvider: graph}
			owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: source})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, owner.Close()) })
			current := validRule(rule.LocateNode, rule.ModeCF)
			current.Sources = []string{"Source"}
			result := Scan(t.Context(), Request{Session: owner, Workers: workers, Policy: &FlowPolicy{CallDepth: 8}, Code: codematch.Request{Root: root, Rules: []*rule.Rule{current, current, validRule(rule.LocateCode, rule.ModeNone)}}})
			require.Len(t, result.Rules, 3)
			for _, item := range result.Rules {
				require.NoError(t, item.Error)
				require.False(t, item.Incomplete)
				require.Len(t, item.Findings, 1)
			}
			require.Equal(t, 1, result.TextDiagnostics.ScannedFiles)
			require.Equal(t, "Source -> Sink (1 hops)", result.Rules[0].Findings[0].Message)
			wantLeases := int32(1)
			if workers > 1 {
				wantLeases = 2
			}
			require.Equal(t, wantLeases, source.calls.Load(), "concurrent graph rules should share one read snapshot per worker")
		})
	}
}

type scanProducer func(context.Context, enrichment.BuildRequest) (*graphquery.EnrichedFactSet, error)

type publishingMemory struct{ *graph_memory.Graph }

// Close satisfies publication ownership for the in-memory fixture, which owns no external handle.
func (publishingMemory) Close() error { return nil }

// Produce delegates bounded native fact extraction for lifecycle regression tests.
func (producer scanProducer) Produce(ctx context.Context, request enrichment.BuildRequest) (*graphquery.EnrichedFactSet, error) {
	return producer(ctx, request)
}

// TestScanNativePublication uses the real publication lock, discovery and coordinator retry path.
// This deterministic lifecycle gate must not be skipped: a publication inside a read lease deadlocks.
func TestScanNativePublication(t *testing.T) {
	borrowed, root, graph := scanSessionGraph(t, false)
	require.NoError(t, borrowed.Close())
	source, err := queryserv.NewPublishSource(publishingMemory{graph})
	require.NoError(t, err)
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: source, Closer: source})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, owner.Close()) })
	store, err := queryserv.NewEnhancementStore(owner, source)
	require.NoError(t, err)
	nodes, err := graph.QueryNodesContext(t.Context(), graph_store.NodeQuery{})
	require.NoError(t, err)
	sinkID := ""
	for _, node := range nodes {
		if node.Name == "Sink" {
			sinkID = node.ID
		}
	}
	require.NotEmpty(t, sinkID)
	caller := &basetypes.Node{Name: "Caller", QualName: "app.Caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "main.go", StartLine: 3, EndLine: 3}
	caller.ID = (basetypes.ToNode{IsResolved: true, Name: caller.Name, QualName: caller.QualName, FilePath: caller.FilePath, StartLine: caller.StartLine, Language: caller.Language}).ToNodeID()
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{caller}, []*basetypes.Edge{
		{From: caller.ID, To: "source", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: caller.ID, To: sinkID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}))
	productions := 0
	coordinator, err := enrichment.NewCoordinator(store, scanProducer(func(_ context.Context, request enrichment.BuildRequest) (*graphquery.EnrichedFactSet, error) {
		productions++
		require.NotEmpty(t, request.Candidates)
		return &graphquery.EnrichedFactSet{Edges: []*basetypes.Edge{{From: "source", To: sinkID, Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved}}}, nil
	}))
	require.NoError(t, err)
	// Native value-flow publication applies to taint queries, never missing call edges.
	current := validRule(rule.LocateNode, rule.ModeTF)
	current.Sources = []string{"Source"}
	request := Request{Session: owner, Enhancement: coordinator, Workers: 2, Policy: &FlowPolicy{CallDepth: 8, ExpansionBudget: &enrichment.FullValueFlowBudget{Enabled: true}}, Code: codematch.Request{Root: root, Rules: []*rule.Rule{current}}}
	result := Scan(t.Context(), request)
	require.NoError(t, result.Rules[0].Error)
	require.False(t, result.Rules[0].Incomplete)
	require.Len(t, result.Rules[0].Findings, 1, "productions=%d owners=%v status=%+v", productions, executionOwners(result.Rules[0]), coordinator.FullValueFlowUpgradeStatusSnapshot())
	require.Equal(t, "taint: Source -> Sink (1 hops)", result.Rules[0].Findings[0].Message)
	require.Equal(t, basetypes.EdgeValueFlow, result.Rules[0].Node.Pair.Paths[0].Edges[0].Kind)
	require.Equal(t, 1, productions)
	require.NotEmpty(t, coordinator.FullValueFlowUpgradeStatusSnapshot())
}

// TestFlowPolicyBounds verifies explicit limits, mode defaults and single-ended query policy.
func TestFlowPolicyBounds(t *testing.T) {
	current := validRule(rule.LocateNode, rule.ModeTF)
	current.Sources = []string{"Source"}
	policy := FlowPolicy{CallDepth: 5, TaintDepth: 7}
	require.Equal(t, 7, policy.Options(current).MaxDepth)
	current.MaxDepth = 3
	require.Equal(t, 3, policy.Budget(current).MaxTraversalDepth)
	policy.ExpansionBudget = &enrichment.FullValueFlowBudget{MaxTraversalNodes: 10}
	require.Equal(t, 3, policy.Options(current).MaxDepth)
	require.Equal(t, 10, policy.Options(current).MaxNodes)
	current.Sources = nil
	require.Equal(t, neighborhoodPathLimit, policy.Options(current).Limit)
	current.Mode = rule.ModeCF
	require.Equal(t, 3, policy.Options(current).MaxDepth)
	current.MaxDepth = 0
	policy.ExpansionBudget = nil
	require.Equal(t, 5, policy.Budget(current).MaxTraversalDepth)
}

// TestNativeExpansionEligibility preserves conflicts, bounded uncertainty and unrelated branch diagnostics.
func TestNativeExpansionEligibility(t *testing.T) {
	current := validRule(rule.LocateNode, rule.ModeTF)
	pair := pathmatch.PairResult{}
	require.True(t, pairExpansionEligible(current, pair))
	for _, code := range []string{graphquery.GapCallSiteConflict, graphquery.GapSlotConflict, graphquery.GapScopeConflict, graphquery.GapInvalidRouteBinding, graphquery.GapAsyncContextUnsupported, graphquery.GapCallbackContextUnsupported} {
		pair.Gaps = []toolscontract.Gap{{Code: code}}
		require.False(t, pairExpansionEligible(current, pair))
	}
	pair.Gaps = nil
	pair.Paths = []toolscontract.GraphPath{{Classification: toolscontract.FlowPathCandidate}}
	require.False(t, pairExpansionEligible(current, pair))
	current.Mode = rule.ModeCF
	require.False(t, pairExpansionEligible(current, pair))
	current.Mode = rule.ModeNone
	require.False(t, pairExpansionEligible(current, pair))
	require.False(t, candidateWithinRoot(t.TempDir(), "../outside.go"))
	require.True(t, candidateWithinRoot("", "any.go"))
	require.True(t, candidateWithinRoot(t.TempDir(), "inside.go"))
	failure := errors.New("backend")
	require.ErrorIs(t, retryReadError(errors.Join(nil, failure)), failure)
}
