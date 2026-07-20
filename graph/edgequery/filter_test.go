package edgequery

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestFilterEdgesDefaultExcludesSpeculative 验证默认查询过滤推测边。
func TestFilterEdgesDefaultExcludesSpeculative(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaSpeculative: true}},
	}

	got := FilterEdges(edges, FilterOptions{})

	assert.Equal(t, []*basetypes.Edge{edges[0]}, got)
}

// TestFilterEdgesIncludeSpeculative 验证显式包含推测边。
func TestFilterEdgesIncludeSpeculative(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative},
	}

	got := FilterEdges(edges, FilterOptions{IncludeSpeculative: true})

	assert.Equal(t, edges, got)
}

// TestFilterEdgesOnlyPrecise 验证 only_precise 只保留 LSP/AST 层级。
func TestFilterEdgesOnlyPrecise(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred},
	}

	got := FilterEdges(edges, FilterOptions{OnlyPrecise: true})

	assert.Equal(t, []*basetypes.Edge{edges[0], edges[1]}, got)
}

// TestFilterEdgesOriginTierAndMinConfidence 验证来源、层级和最小置信分过滤。
func TestFilterEdgesOriginTierAndMinConfidence(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched},
		{From: "a", To: "d", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginLSPDispatch},
	}

	originFiltered := FilterEdges(edges, FilterOptions{Origins: []string{basetypes.OriginTextMatched}})
	tierFiltered := FilterEdges(edges, FilterOptions{Tiers: []string{basetypes.TierAST}})
	confidenceFiltered := FilterEdges(edges, FilterOptions{MinConfidence: 0.9})

	assert.Equal(t, []*basetypes.Edge{edges[1]}, originFiltered)
	assert.Equal(t, []*basetypes.Edge{edges[0]}, tierFiltered)
	assert.Equal(t, []*basetypes.Edge{edges[0], edges[2]}, confidenceFiltered)
}

// TestOutEdgesUsesReader 验证查询包装器读取并过滤出边。
func TestOutEdgesUsesReader(t *testing.T) {
	store := graph_memory.New()
	store.AddEdge(&basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	store.AddEdge(&basetypes.Edge{From: "a", To: "c", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched})

	got := OutEdges(store, "a", FilterOptions{OnlyPrecise: true})

	assert.Len(t, got, 1)
	assert.Equal(t, "b", got[0].To)
}
