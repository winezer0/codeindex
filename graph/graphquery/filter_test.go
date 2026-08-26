package graphquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

func TestFilterEdgesDefaultExcludesSpeculative(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaSpeculative: true}},
	}
	assert.Equal(t, []*basetypes.Edge{edges[0]}, FilterEdges(edges, FilterOptions{}))
}

func TestFilterEdgesIncludeSpeculative(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative},
	}
	assert.Equal(t, edges, FilterEdges(edges, FilterOptions{IncludeSpeculative: true}))
}

func TestFilterEdgesOnlyPrecise(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred},
	}
	assert.Equal(t, edges[:2], FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{States: []ResolutionState{StateConfirmed}}}))
}

func TestFilterEdgesOriginTierAndMinConfidence(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPDispatch},
	}
	assert.Equal(t, []*basetypes.Edge{edges[1]}, FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{AllowedOrigins: []string{basetypes.OriginTextMatched}}}))
	assert.Equal(t, []*basetypes.Edge{edges[0]}, FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{AllowedOrigins: []string{basetypes.OriginASTResolved}}}))
	assert.Equal(t, []*basetypes.Edge{edges[0], edges[2]}, FilterEdges(edges, FilterOptions{Confidence: ConfidenceFilter{MinConfidence: 0.9}}))
}

func TestOutEdgesUsesReader(t *testing.T) {
	store := graph_memory.New()
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	store.AddEdgeContext(context.Background(), &basetypes.Edge{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched})
	got, err := OutEdgesContext(context.Background(), store, "a", FilterOptions{Confidence: ConfidenceFilter{States: []ResolutionState{StateConfirmed}}})
	assert.NoError(t, err)
	assert.Len(t, got, 1)
	assert.Equal(t, "b", got[0].To)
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

func TestValidateOptionsReportsUnknownFamilyWithoutBroadeningFilter(t *testing.T) {
	opts := FilterOptions{AllowedFamilies: []basetypes.RelationFamily{"typo"}}
	diagnostics := ValidateOptions(opts)
	assert.Len(t, diagnostics, 2)
	assert.Equal(t, DiagnosticUnknownFamily, diagnostics[0].Code)
	assert.Empty(t, FilterEdges([]*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}}, opts))
}

func TestEvaluateUsesOriginScore(t *testing.T) {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}
	assert.True(t, Evaluate(edge, FilterOptions{Confidence: ConfidenceFilter{MinConfidence: 0.65}}).Allowed)
	assert.False(t, Evaluate(edge, FilterOptions{Confidence: ConfidenceFilter{MinConfidence: 0.75}}).Allowed)
}

func TestResolutionStateOfModuleUnresolvedTargetPreservesCandidateMeaning(t *testing.T) {
	withoutCandidates := &basetypes.Edge{
		From: "source", To: basetypes.ToNode{
			NodeKind: basetypes.KindModule, PkgName: "example.com/missing",
			Language: basetypes.LanguageGo, Version: "v1.0.0",
		}.ToNodeID(), Kind: basetypes.EdgeDependsOnModule,
	}
	assert.Equal(t, StateUnresolved, ResolutionStateOf(withoutCandidates))

	withCandidates := &basetypes.Edge{
		From: "source", To: withoutCandidates.To, Kind: basetypes.EdgeDependsOnModule,
		Meta: map[string]any{basetypes.MetaCandidateIDs: []string{"NODE::candidate"}},
	}
	assert.Equal(t, StatePotential, ResolutionStateOf(withCandidates))
}
