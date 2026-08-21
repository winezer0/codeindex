package resolver

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestUpgradeWeakOriginPromotesBuiltinAndSyntheticTargets(t *testing.T) {
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{
		"builtin":   {ID: "builtin", Kind: basetypes.KindMethod, Meta: map[string]any{basetypes.MetaBuiltin: true}},
		"synthetic": {ID: "synthetic", Kind: basetypes.KindMethod, Meta: map[string]any{basetypes.MetaSynthetic: true}},
	}}
	for _, target := range []string{"builtin", "synthetic"} {
		edge := &basetypes.Edge{To: target, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched}
		require.True(t, upgradeWeakOrigin(ctx, edge))
		require.Equal(t, basetypes.OriginASTInferred, edge.Origin)
		require.NotEqual(t, basetypes.OriginTextMatched, edge.Origin)
	}
}

func TestUpgradeWeakOriginPromotesConcreteInheritedCall(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, TypeName: "Child", ScopeID: "scope"}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindMethod, TypeName: "Parent", FilePath: "parent.cpp", ScopeID: "scope"}
	ctx := &ResolverContext{
		nodeByID:    map[string]*basetypes.Node{"caller": caller, "target": target},
		typeParents: map[string]map[string]struct{}{"Child": {"Parent": {}}},
	}
	edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched}
	require.True(t, upgradeWeakOrigin(ctx, edge))
	require.Equal(t, basetypes.OriginASTResolved, edge.Origin)
	require.Equal(t, target.ID, edge.To)
}

func TestUpgradeWeakOriginPromotesArgOfFromStrongCallsite(t *testing.T) {
	ctx := &ResolverContext{edges: []*basetypes.Edge{
		{Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10, Origin: basetypes.OriginASTResolved},
	}}
	edge := &basetypes.Edge{Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, Origin: basetypes.OriginTextMatched}
	require.True(t, upgradeWeakOrigin(ctx, edge))
	require.Equal(t, basetypes.OriginASTInferred, edge.Origin)
}
