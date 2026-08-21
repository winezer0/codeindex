package resolver

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveMethodCall_UsesPromotedMethodSetWithoutInheritance(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
	embedded := makeNode("embedded", basetypes.KindType, "Embedded", "main.go", "demo")
	run := &basetypes.Node{ID: "embedded.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Embedded", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.ToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: map[string]any{basetypes.MetaReceiverType: "Wrapper"},
	}
	compose := &basetypes.Edge{
		From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3,
		Meta: map[string]any{
			basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded,
			basetypes.MetaPromotesMethods: true,
		},
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, embedded, run}, []*basetypes.Edge{compose, call}))

	require.Equal(t, 1, mustResolveAll(t, New(store)))
	resolved := findEdge(store, caller.ID, run.ID, basetypes.EdgeCalls)
	require.NotNil(t, resolved)
	require.NotContains(t, typeParentNames(mustBuildResolverContext(t, ctx, store), "Wrapper"), "Embedded")
}

func TestResolveMethodCall_NestedPromotionAndDirectMethodShadowing(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
	embedded := makeNode("embedded", basetypes.KindType, "Embedded", "main.go", "demo")
	base := makeNode("base", basetypes.KindType, "Base", "main.go", "demo")
	baseRun := &basetypes.Node{ID: "base.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Base", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	makeCall := func(line int) *basetypes.Edge {
		return &basetypes.Edge{
			From: caller.ID,
			To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.ToNodeID(),
			Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: line,
			Meta: map[string]any{basetypes.MetaReceiverType: "Wrapper"},
		}
	}
	edges := []*basetypes.Edge{
		{From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3, Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true}},
		{From: embedded.ID, To: base.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 4, Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true}},
		makeCall(12), makeCall(13),
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, embedded, base, baseRun}, edges))

	require.Equal(t, 2, mustResolveAll(t, New(store)))
	require.NotNil(t, findEdge(store, caller.ID, baseRun.ID, basetypes.EdgeCalls))
}

func TestResolveMethodCall_DirectMethodShadowsPromotedMethod(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
	embedded := makeNode("embedded", basetypes.KindType, "Embedded", "main.go", "demo")
	wrapperRun := &basetypes.Node{ID: "wrapper.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Wrapper", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	embeddedRun := &basetypes.Node{ID: "embedded.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Embedded", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.ToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: map[string]any{basetypes.MetaReceiverType: "Wrapper"},
	}
	compose := &basetypes.Edge{From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3, Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true}}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, embedded, wrapperRun, embeddedRun}, []*basetypes.Edge{compose, call}))

	require.Equal(t, 1, mustResolveAll(t, New(store)))
	require.NotNil(t, findEdge(store, caller.ID, wrapperRun.ID, basetypes.EdgeCalls))
	require.Nil(t, findEdge(store, caller.ID, embeddedRun.ID, basetypes.EdgeCalls))
}

func TestResolveMethodCall_DoesNotGuessBetweenSameDepthPromotedMethods(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
	left := makeNode("left", basetypes.KindType, "Left", "main.go", "demo")
	right := makeNode("right", basetypes.KindType, "Right", "main.go", "demo")
	leftRun := &basetypes.Node{ID: "left.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Left", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	rightRun := &basetypes.Node{ID: "right.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Right", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.ToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: map[string]any{basetypes.MetaReceiverType: "Wrapper"},
	}
	compose := func(to string, line int) *basetypes.Edge {
		return &basetypes.Edge{From: wrapper.ID, To: to, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: line, Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true}}
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, left, right, leftRun, rightRun}, []*basetypes.Edge{compose(left.ID, 3), compose(right.ID, 4), call}))

	mustResolveAll(t, New(store))
	require.Nil(t, findEdge(store, caller.ID, leftRun.ID, basetypes.EdgeCalls))
	require.Nil(t, findEdge(store, caller.ID, rightRun.ID, basetypes.EdgeCalls))
}

func TestResolveMethodCall_IsolatesMethodSetsByScopeAndPackage(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	scope1, err := scope.BuildScopeID("workspace", "repo1", ".")
	require.NoError(t, err)
	scope2, err := scope.BuildScopeID("workspace", "repo2", ".")
	require.NoError(t, err)
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.go", PkgName: "pkg1", ScopeID: "scope1"}
	wrapper1 := &basetypes.Node{ID: "wrapper1", Kind: basetypes.KindType, Name: "Wrapper", FilePath: "main.go", PkgName: "pkg1", ScopeID: "scope1"}
	embedded1 := &basetypes.Node{ID: "embedded1", Kind: basetypes.KindType, Name: "Embedded", FilePath: "main.go", PkgName: "pkg1", ScopeID: "scope1"}
	run1 := &basetypes.Node{ID: "run1", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Embedded", FilePath: "main.go", PkgName: "pkg1", ScopeID: "scope1"}
	wrapper2 := &basetypes.Node{ID: "wrapper2", Kind: basetypes.KindType, Name: "Wrapper", FilePath: "other.go", PkgName: "pkg2", ScopeID: "scope2"}
	embedded2 := &basetypes.Node{ID: "embedded2", Kind: basetypes.KindType, Name: "Embedded", FilePath: "other.go", PkgName: "pkg2", ScopeID: "scope2"}
	run2 := &basetypes.Node{ID: "run2", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Embedded", FilePath: "other.go", PkgName: "pkg2", ScopeID: "scope2"}
	call := &basetypes.Edge{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12, Meta: map[string]any{basetypes.MetaReceiverType: "Wrapper"}}
	compose := func(from, to string, line int) *basetypes.Edge {
		return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: line, Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true}}
	}
	for _, node := range []*basetypes.Node{caller, wrapper1, embedded1, run1} {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace", "repo1", ".", scope1
	}
	for _, node := range []*basetypes.Node{wrapper2, embedded2, run2} {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace", "repo2", ".", scope2
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper1, embedded1, run1, wrapper2, embedded2, run2}, []*basetypes.Edge{compose(wrapper1.ID, embedded1.ID, 3), compose(wrapper2.ID, embedded2.ID, 4), call}))

	require.Equal(t, 1, mustResolveAll(t, New(store)))
	require.NotNil(t, findEdge(store, caller.ID, run1.ID, basetypes.EdgeCalls))
	require.Nil(t, findEdge(store, caller.ID, run2.ID, basetypes.EdgeCalls))
}

func TestResolveMethodCall_DeduplicatesSameCallsiteAfterPromotion(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
	embedded := makeNode("embedded", basetypes.KindType, "Embedded", "main.go", "demo")
	run := &basetypes.Node{ID: "embedded.run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Embedded", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	compose := &basetypes.Edge{From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3, Meta: map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true}}
	makeCall := func(target string) *basetypes.Edge {
		return &basetypes.Edge{From: caller.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12, Meta: map[string]any{basetypes.MetaReceiverType: "Wrapper"}}
	}
	first := makeCall(basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.ToNodeID())
	first.Vias = []string{"parser.call"}
	second := makeCall(basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo, PkgName: "demo"}.ToNodeID())
	second.Vias = []string{"resolver.call"}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, embedded, run}, []*basetypes.Edge{compose, first, second}))

	mustResolveAll(t, New(store))
	calls := graph_testutil.OutEdges(t, ctx, store, caller.ID)
	var resolved int
	for _, edge := range calls {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == run.ID {
			resolved++
		}
	}
	require.Equal(t, 1, resolved)
	resolvedEdge := findEdge(store, caller.ID, run.ID, basetypes.EdgeCalls)
	require.ElementsMatch(t, []string{"parser.call", "resolver.call"}, resolvedEdge.Vias)
}

func typeParentNames(ctx *ResolverContext, child string) []string {
	parents := ctx.typeParents[child]
	result := make([]string, 0, len(parents))
	for parent := range parents {
		result = append(result, parent)
	}
	return result
}
