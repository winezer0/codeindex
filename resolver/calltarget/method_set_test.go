package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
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
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: receiverTypeMeta("Wrapper"),
	}
	compose := &basetypes.Edge{
		From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3,
		Meta: map[string]any{
			basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded,
			basetypes.MetaPromotesMethods: true,
			basetypes.MetaEmbeddedPointer: false,
		},
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, embedded, run}, []*basetypes.Edge{compose, call}))
	require.Equal(t, 1, mustResolveAll(t, New(store)))
	resolved := findEdge(store, caller.ID, run.ID, basetypes.EdgeCalls)
	require.NotNil(t, resolved)
	require.NotContains(t, typeParentNames(mustBuildResolverContext(t, ctx, store), "Wrapper"), "Embedded")
}
func TestResolveMethodCall_DoesNotPromoteOrdinaryComposition(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
	address := makeNode("address", basetypes.KindType, "Address", "main.go", "demo")
	touch := &basetypes.Node{ID: "address.touch", Kind: basetypes.KindMethod, Name: "Touch", TypeName: "Address", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Touch", Method: "Touch", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: receiverTypeMeta("Wrapper"),
	}
	compose := &basetypes.Edge{From: wrapper.ID, To: address.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, address, touch}, []*basetypes.Edge{compose, call}))
	mustResolveAll(t, New(store))
	require.Nil(t, findEdge(store, caller.ID, touch.ID, basetypes.EdgeCalls))
	require.Empty(t, typeParentNames(mustBuildResolverContext(t, ctx, store), "Wrapper"))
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
			To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.InitToNodeID(),
			Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: line,
			Meta: receiverTypeMeta("Wrapper"),
		}
	}
	edges := []*basetypes.Edge{
		{From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3, Meta: embeddedCompositionMetaForTest(false)},
		{From: embedded.ID, To: base.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 4, Meta: embeddedCompositionMetaForTest(false)},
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
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: receiverTypeMeta("Wrapper"),
	}
	compose := &basetypes.Edge{From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3, Meta: embeddedCompositionMetaForTest(false)}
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
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12,
		Meta: receiverTypeMeta("Wrapper"),
	}
	compose := func(to string, line int) *basetypes.Edge {
		return &basetypes.Edge{From: wrapper.ID, To: to, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: line, Meta: embeddedCompositionMetaForTest(false)}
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
	call := &basetypes.Edge{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12, Meta: receiverTypeMeta("Wrapper")}
	compose := func(from, to string, line int) *basetypes.Edge {
		return &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: line, Meta: embeddedCompositionMetaForTest(false)}
	}
	for _, node := range []*basetypes.Node{caller, wrapper1, embedded1, run1} {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace", "repo1", ".", scope1
	}
	for _, node := range []*basetypes.Node{wrapper2, embedded2, run2} {
		node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace", "repo2", ".", scope2
		node.InitNodeID()
	}
	for _, node := range []*basetypes.Node{caller, wrapper1, embedded1, run1} {
		node.InitNodeID()
	}
	call.From = caller.ID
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
	compose := &basetypes.Edge{From: wrapper.ID, To: embedded.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Line: 3, Meta: embeddedCompositionMetaForTest(false)}
	makeCall := func(target string) *basetypes.Edge {
		return &basetypes.Edge{From: caller.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 12, Meta: receiverTypeMeta("Wrapper")}
	}
	first := makeCall(basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo}.InitToNodeID())
	first.Vias = []string{"parser.call"}
	second := makeCall(basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", Method: "Run", Language: basetypes.LanguageGo, PkgName: "demo"}.InitToNodeID())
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

// TestResolveMethodCall_DropsQueuedReindexWhenDeduplicatingPromotedCallsite rejects stale queued rewrites.
func TestResolveMethodCall_DropsQueuedReindexWhenDeduplicatingPromotedCallsite(t *testing.T) {
	store := newTestStore()
	nodes, calls := promotedMutationFixture(t)
	require.NoError(t, store.AddBatchContext(t.Context(), nodes, calls))
	mustResolveAll(t, New(store))
	remaining := readMutationEdges(t, store)
	require.Len(t, remaining, 1, "both the unresolved edge and its queued rewrite must disappear")
	require.Equal(t, nodes[0].ID, remaining[0].From)
	require.Equal(t, nodes[2].ID, remaining[0].To)
	require.Equal(t, []string{"test.existing", "test.promoted"}, remaining[0].Vias)
	require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))
}

func TestResolveMethodCall_ResolvesCrossPackageEmbeddingByImportTarget(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "src/main.go", "app")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "src/main.go", "app")
	localClient := makeNode("local-client", basetypes.KindType, "Client", "src/client.go", "app")
	targetFile := makeNode("client-file", basetypes.KindFile, "client.go", "pkg/client/client.go", "client")
	targetFile.UnitID = "client-unit"
	remoteClient := makeNode("remote-client", basetypes.KindType, "Client", "pkg/client/client.go", "client")
	remoteMethod := &basetypes.Node{ID: "remote-client.ping", Kind: basetypes.KindMethod, Name: "Ping", TypeName: "Client", FilePath: "pkg/client/client.go", PkgName: "client", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Ping", Method: "Ping", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "src/main.go", Meta: receiverTypeMeta("Wrapper"),
	}
	compose := &basetypes.Edge{
		From: wrapper.ID, To: basetypes.ToNode{NodeKind: basetypes.KindType, Name: "client.Client", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeComposes, SourceFile: "src/main.go", Meta: embeddedCompositionMetaForTest(false),
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, localClient, targetFile, remoteClient, remoteMethod}, []*basetypes.Edge{compose, call}))
	persistResolverTestImport(t, store, resolverTestImport{
		filePath: "src/main.go", language: basetypes.LanguageGo,
		importPath: "pkg/client", localName: "client",
		bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject, targetUnitID: targetFile.UnitID,
	})
	resolver := New(store)
	resolverContext := mustBuildResolverContext(t, ctx, store)
	require.True(t, mustResolveEdge(t, resolver, resolverContext, call))
	require.Equal(t, remoteMethod.ID, call.To)
}
func TestResolveMethodCall_DoesNotUseImportBasenameFallback(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "src/main.go", "app")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "src/main.go", "app")
	wrongClient := makeNode("wrong-client", basetypes.KindType, "Client", "other/client.go", "client")
	wrongMethod := &basetypes.Node{ID: "wrong-client.ping", Kind: basetypes.KindMethod, Name: "Ping", TypeName: "Client", FilePath: "other/client.go", PkgName: "client", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Ping", Method: "Ping", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "src/main.go", Meta: receiverTypeMeta("Wrapper"),
	}
	compose := &basetypes.Edge{
		From: wrapper.ID, To: basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Client", PkgName: "client", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeComposes, SourceFile: "src/main.go", Meta: embeddedCompositionMetaForTest(false),
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, wrongClient, wrongMethod}, []*basetypes.Edge{compose, call}))
	mustResolveAll(t, New(store))
	require.Nil(t, findEdge(store, caller.ID, wrongMethod.ID, basetypes.EdgeCalls))
}
func TestResolveMethodCall_DoesNotGuessQualifiedEmbeddingWithoutImportBinding(t *testing.T) {
	ctx := context.Background()
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "app")
	wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "app")
	localClient := makeNode("local-client", basetypes.KindType, "Client", "client.go", "app")
	localMethod := &basetypes.Node{ID: "local-client.ping", Kind: basetypes.KindMethod, Name: "Ping", TypeName: "Client", FilePath: "client.go", PkgName: "app", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{
		From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Ping", Method: "Ping", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Meta: receiverTypeMeta("Wrapper"),
	}
	compose := &basetypes.Edge{
		From: wrapper.ID, To: basetypes.ToNode{NodeKind: basetypes.KindType, Name: "other.Client", Language: basetypes.LanguageGo}.InitToNodeID(),
		Kind: basetypes.EdgeComposes, SourceFile: "main.go", Meta: embeddedCompositionMetaForTest(false),
	}
	require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, localClient, localMethod}, []*basetypes.Edge{compose, call}))
	mustResolveAll(t, New(store))
	require.Nil(t, findEdge(store, caller.ID, localMethod.ID, basetypes.EdgeCalls))
}

// TestResolveComposition_AnnotatesUnresolvedTarget persists evidence independently of backend pointer aliases.
func TestResolveComposition_AnnotatesUnresolvedTarget(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			ctx := context.Background()
			var store graph_store.Store = newTestStore()
			if backend == "sqlite" {
				sqlite, err := graph_sqlite.Open(":memory:")
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, sqlite.Close()) })
				store = sqlite
			}
			wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
			compose := &basetypes.Edge{
				From:       wrapper.ID,
				To:         basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Missing", Language: basetypes.LanguageGo}.InitToNodeID(),
				Kind:       basetypes.EdgeComposes,
				SourceFile: "main.go",
				Meta:       map[string]any{basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded, basetypes.MetaPromotesMethods: true, basetypes.MetaEmbeddedPointer: false},
			}
			require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{wrapper}, []*basetypes.Edge{compose}))
			mustResolveAll(t, New(store))
			var resolvedCompose *basetypes.Edge
			for _, edge := range graph_testutil.OutEdges(t, ctx, store, wrapper.ID) {
				if edge.Kind == basetypes.EdgeComposes && edge.To == compose.To {
					resolvedCompose = edge
				}
			}
			require.NotNil(t, resolvedCompose)
			require.Equal(t, basetypes.ResolverReasonCompositionTargetUnresolved, resolvedCompose.Meta[basetypes.MetaResolverReason])
		})
	}
}

func TestResolveMethodCall_RespectsEmbeddedPointerMethodSets(t *testing.T) {
	tests := []struct {
		name            string
		receiverType    string
		embeddedPointer bool
		methodPointer   bool
		wantResolved    bool
	}{
		{name: "value embeds value receiver", receiverType: "Wrapper", wantResolved: true},
		{name: "value does not promote pointer receiver through value embedding", receiverType: "Wrapper", methodPointer: true},
		{name: "pointer promotes pointer receiver through value embedding", receiverType: "*Wrapper", methodPointer: true, wantResolved: true},
		{name: "value promotes pointer receiver through pointer embedding", receiverType: "Wrapper", embeddedPointer: true, methodPointer: true, wantResolved: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			store := newTestStore()
			caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "demo")
			wrapper := makeNode("wrapper", basetypes.KindType, "Wrapper", "main.go", "demo")
			base := makeNode("base", basetypes.KindType, "Base", "main.go", "demo")
			method := &basetypes.Node{ID: "base.touch", Kind: basetypes.KindMethod, Name: "Touch", TypeName: "Base", FilePath: "main.go", PkgName: "demo", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaRecvIsPtr: tt.methodPointer}}
			call := &basetypes.Edge{
				From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Touch", Method: "Touch", Language: basetypes.LanguageGo}.InitToNodeID(),
				Kind: basetypes.EdgeCalls, SourceFile: "main.go", Meta: receiverTypeMeta(tt.receiverType),
			}
			compose := &basetypes.Edge{From: wrapper.ID, To: base.ID, Kind: basetypes.EdgeComposes, SourceFile: "main.go", Meta: embeddedCompositionMetaForTest(tt.embeddedPointer)}
			require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{caller, wrapper, base, method}, []*basetypes.Edge{compose, call}))
			mustResolveAll(t, New(store))
			resolved := findEdge(store, caller.ID, method.ID, basetypes.EdgeCalls) != nil
			require.Equal(t, tt.wantResolved, resolved)
		})
	}
}
func embeddedCompositionMetaForTest(pointer bool) map[string]any {
	return map[string]any{
		basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded,
		basetypes.MetaPromotesMethods: true,
		basetypes.MetaEmbeddedPointer: pointer,
	}
}
func typeParentNames(ctx *ResolverContext, child string) []string {
	parents := ctx.typeParents[child]
	result := make([]string, 0, len(parents))
	for parent := range parents {
		result = append(result, parent)
	}
	return result
}
