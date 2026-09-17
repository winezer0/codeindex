package traverse

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

func TestFilterEdgesDefaultIncludesEveryOrigin(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative},
	}
	assert.Equal(t, edges, FilterEdges(edges, FilterOptions{}))
}
func TestFilterEdgesOnlyPrecise(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred},
	}
	assert.Equal(t, edges[:2], FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{
		States: []ResolutionState{querypolicy.StateResolved}, Origins: []string{basetypes.OriginLSPResolved, basetypes.OriginASTResolved},
	}}))
}
func TestFilterEdgesOriginAllowlist(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPDispatch},
	}
	assert.Equal(t, []*basetypes.Edge{edges[1]}, FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginTextMatched}}}))
	assert.Equal(t, []*basetypes.Edge{edges[0]}, FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}}))
}
func TestOutEdgesUsesReader(t *testing.T) {
	store := graph_memory.New()
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched})
	got, err := FilterOutEdgesContext(context.Background(), store, "a", FilterOptions{Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}})
	assert.NoError(t, err)
	assert.Len(t, got, 1)
	assert.Equal(t, "b", got[0].To)
}

func TestInEdgesUsesReader(t *testing.T) {
	store := graph_memory.New()
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "c", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched})

	got, err := FilterInEdgesContext(context.Background(), store, "b", FilterOptions{Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginTextMatched}}})
	assert.NoError(t, err)
	assert.Len(t, got, 1)
	assert.Equal(t, "c", got[0].From)
}

func TestFilterAllEdgesReadsAndFiltersSnapshot(t *testing.T) {
	store := graph_memory.New()
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "c", Kind: basetypes.EdgeWrites, Origin: basetypes.OriginASTResolved})

	got, err := FilterAllEdgesContext(context.Background(), store, FilterOptions{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}})
	assert.NoError(t, err)
	assert.Equal(t, []*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}, got)
}
func TestFilterEdgesSupportsKindAndFamilyUnion(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeWrites, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "d", Kind: basetypes.EdgeDefines, Origin: basetypes.OriginASTResolved},
	}
	got := FilterEdges(edges, FilterOptions{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, AllowedFamilies: []basetypes.RelationFamily{basetypes.RelationAccess}})
	assert.Equal(t, edges[:2], got)
}

func TestFilterEdgesSupportsIndependentRelationLayers(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "contract", Kind: basetypes.EdgeProvides},
		{From: "a", To: "event", Kind: basetypes.EdgeEmits},
		{From: "a", To: "call", Kind: basetypes.EdgeCalls},
	}
	assert.Equal(t, []*basetypes.Edge{edges[0]}, FilterEdges(edges, FilterOptions{
		AllowedLayers: []basetypes.RelationLayer{basetypes.RelationLayerContract},
	}))
	assert.Equal(t, edges[1:], FilterEdges(edges, FilterOptions{
		AllowedLayers: []basetypes.RelationLayer{basetypes.RelationLayerFact},
	}))
	assert.Equal(t, []*basetypes.Edge{edges[0]}, FilterEdges(edges, FilterOptions{
		AllowedKinds:  []basetypes.EdgeKind{basetypes.EdgeProvides, basetypes.EdgeEmits},
		AllowedLayers: []basetypes.RelationLayer{basetypes.RelationLayerContract},
	}))
}

func TestValidateOptionsReportsUnknownRelationLayer(t *testing.T) {
	diagnostics := ValidateOptions(FilterOptions{AllowedLayers: []basetypes.RelationLayer{"future"}})
	assert.Equal(t, []Diagnostic{
		{Code: DiagnosticUnknownLayer, Layer: basetypes.RelationLayer("future"), Message: `relation layer "future" is not supported`, Count: 1},
		{Code: DiagnosticEmptyLayer, Message: "relation layer selection expanded to no edge kinds", Count: 1},
	}, diagnostics)
}
func TestValidateOptionsReportsUnknownFamilyWithoutBroadeningFilter(t *testing.T) {
	opts := FilterOptions{AllowedFamilies: []basetypes.RelationFamily{"typo"}}
	diagnostics := ValidateOptions(opts)
	assert.Len(t, diagnostics, 2)
	assert.Equal(t, DiagnosticUnknownFamily, diagnostics[0].Code)
	assert.Empty(t, FilterEdges([]*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}}, opts))
}
func TestValidateOptionsReportsUnknownConfidenceSelectors(t *testing.T) {
	diagnostics := ValidateOptions(FilterOptions{Confidence: ConfidenceFilter{
		Origins: []string{basetypes.OriginASTResolved, "unsupported", "unsupported"},
		States:  []ResolutionState{querypolicy.StateResolved, ResolutionState("invalid"), ResolutionState("invalid")},
	}})
	assert.Equal(t, []Diagnostic{
		{Code: DiagnosticUnknownOrigin, Message: `edge origin "unsupported" is not supported`, Count: 1},
		{Code: DiagnosticUnknownState, Message: `resolution state "invalid" is not supported`, Count: 1},
	}, diagnostics)
}
func TestEvaluateUsesOriginAllowlist(t *testing.T) {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}
	assert.True(t, Evaluate(edge, FilterOptions{Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTInferred}}}).Allowed)
	assert.False(t, Evaluate(edge, FilterOptions{Confidence: ConfidenceFilter{Origins: []string{basetypes.OriginASTResolved}}}).Allowed)
}
func TestResolutionStateOfModuleUnresolvedTargetPreservesCandidateMeaning(t *testing.T) {
	withoutCandidates := &basetypes.Edge{
		From: "source", To: basetypes.ToNode{
			NodeKind: basetypes.KindModule, PkgName: "example.com/missing",
			Language: basetypes.LanguageGo, Version: "v1.0.0",
		}.ToNodeID(), Kind: basetypes.EdgeDependsOnModule,
	}
	assert.Equal(t, querypolicy.StateUnresolved, ResolutionStateOf(withoutCandidates))
	withCandidates := &basetypes.Edge{
		From: "source", To: withoutCandidates.To, Kind: basetypes.EdgeDependsOnModule,
		Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "NODE::candidate", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test candidate"}}}}},
	}
	assert.Equal(t, querypolicy.StateUnresolved, ResolutionStateOf(withCandidates))
}
