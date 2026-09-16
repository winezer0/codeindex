package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveSyntheticUnresolvedMarksLowConfidence verifies dynamic fallback metadata.
func TestResolveSyntheticUnresolvedMarksLowConfidence(t *testing.T) {
	tests := []struct {
		name       string
		edgeKind   basetypes.EdgeKind
		nodeKind   basetypes.NodeKind
		wantOrigin string
		wantReason string
	}{
		{name: "field read", edgeKind: basetypes.EdgeReads, nodeKind: basetypes.KindField, wantOrigin: basetypes.OriginSpeculative, wantReason: basetypes.ResolverReasonCrossFileOrDynamic},
		{name: "argument target", edgeKind: basetypes.EdgeArgOf, nodeKind: basetypes.KindFunction, wantOrigin: basetypes.OriginSpeculative, wantReason: basetypes.ResolverReasonUnresolvedTarget},
		{name: "annotation", edgeKind: basetypes.EdgeAnnotated, nodeKind: basetypes.KindType, wantOrigin: basetypes.OriginSpeculative, wantReason: basetypes.ResolverReasonUnresolvedTarget},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := graph_memory.New()
			store.AddNodeContext(context.Background(), &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: "go"})
			edge := &basetypes.Edge{From: "caller", Kind: test.edgeKind}
			resolver := New(store)
			resolved := resolver.resolveSyntheticUnresolved(&ResolverContext{
				context:  context.Background(),
				nodeByID: map[string]*basetypes.Node{"caller": {ID: "caller", Language: "go"}},
			}, edge, basetypes.ToNode{}, "dynamicTarget")
			require.True(t, resolved)
			assert.Equal(t, test.wantOrigin, edge.Origin)
			assert.Equal(t, true, edge.Meta[basetypes.MetaSynthetic])
			assert.Equal(t, test.wantReason, edge.Meta[basetypes.MetaResolverReason])
			target := basetypes.ToNodeFromID(edge.To)
			assert.False(t, target.IsResolved)
			assert.Equal(t, test.nodeKind, target.NodeKind)
			assert.Nil(t, graph_testutil.Node(t, context.Background(), store, edge.To))
		})
	}
}

// TestResolveCatalogFieldUsesExactReceiverEvidence verifies catalog-backed read materialization.
func TestResolveCatalogFieldUsesExactReceiverEvidence(t *testing.T) {
	store := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	caller := canonicalScopedNode(&basetypes.Node{
		ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
	})
	require.NoError(t, store.AddNodeContext(context.Background(), caller))
	edge := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Body", Language: basetypes.LanguageGo, ScopeID: scopeID}.ToNodeID(),
		Kind: basetypes.EdgeReads,
		Meta: map[string]any{basetypes.MetaReceiverType: "Request", basetypes.MetaImportPath: "net/http"},
	}
	require.NoError(t, store.AddEdgeContext(context.Background(), edge))
	resolver := New(store)
	resolverCtx := mustBuildResolverContext(t, context.Background(), store)
	changed, err := resolver.resolveCatalogField(resolverCtx, edge, "Body")
	require.NoError(t, err)
	require.True(t, changed)
	require.False(t, basetypes.IsUnresolvedTarget(edge.To), "edge=%#v", edge)
	target := graph_testutil.Node(t, context.Background(), store, edge.To)
	require.Equal(t, basetypes.KindField, target.Kind)
	require.Equal(t, "net/http", target.PkgName)
}

func TestResolveCatalogImportedValueRequiresExactEvidence(t *testing.T) {
	store := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	caller := canonicalScopedNode(&basetypes.Node{
		ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
	})
	require.NoError(t, store.AddNodeContext(context.Background(), caller))
	edge := &basetypes.Edge{
		From: caller.ID, Kind: basetypes.EdgeReads,
		To:                 basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "DebugMode", Language: basetypes.LanguageGo}.ToNodeID(),
		ResolutionEvidence: basetypes.EvidenceExplicitImport,
	}
	resolver := New(store)
	resolverCtx := mustBuildResolverContext(t, context.Background(), store)
	changed, err := resolver.resolveCatalogImportedValue(resolverCtx, edge, importedSymbol{
		name: "DebugMode", importPath: "github.com/gin-gonic/gin",
	})
	require.NoError(t, err)
	require.True(t, changed)
	target := graph_testutil.Node(t, context.Background(), store, edge.To)
	require.NotNil(t, target)
	require.Equal(t, basetypes.KindConstant, target.Kind)
	require.Equal(t, basetypes.ResolutionExternal, edge.ResolutionState)

	missing := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeReads}
	changed, err = resolver.resolveCatalogImportedValue(resolverCtx, missing, importedSymbol{
		name: "DebugMode", importPath: "github.com/gin-gonic/gin-extra",
	})
	require.NoError(t, err)
	require.False(t, changed)
}

func TestResolveCatalogImportedValueUsesStandardLibraryIdentity(t *testing.T) {
	store := graph_memory.New()
	caller := canonicalScopedNode(&basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo})
	require.NoError(t, store.AddNodeContext(context.Background(), caller))
	edge := &basetypes.Edge{
		From: caller.ID, Kind: basetypes.EdgeReads,
		To:                 basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "ModePerm", Language: basetypes.LanguageGo}.ToNodeID(),
		ResolutionEvidence: basetypes.EvidenceExplicitImport,
	}
	resolver := New(store)
	resolverCtx := mustBuildResolverContext(t, context.Background(), store)
	changed, err := resolver.resolveCatalogImportedValue(resolverCtx, edge, importedSymbol{name: "ModePerm", importPath: "os"})
	require.NoError(t, err)
	require.True(t, changed)
	target := graph_testutil.Node(t, context.Background(), store, edge.To)
	require.Equal(t, basetypes.KindConstant, target.Kind)
	require.Equal(t, basetypes.SystemLayerStdlib, target.SystemLayer)
	require.Equal(t, basetypes.ModuleStandardLibrary, target.ModuleClass)
	require.Equal(t, basetypes.ModuleStandardLibrary, edge.TargetModuleClass)
}

// TestResolveSyntheticUnresolvedInheritsCallerPkgName verifies synthetic placeholders inherit caller package context.
func TestResolveSyntheticUnresolvedInheritsCallerPkgName(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "pkg/caller.go", PkgName: "example/pkg", Language: basetypes.LanguageGo,
	})
	edge := &basetypes.Edge{
		From: "caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindField, Name: "dynamicField", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeReads,
	}
	store.AddEdgeContext(context.Background(), edge)
	count := mustResolveAll(t, New(store))
	require.Equal(t, 1, count)
	resolved := requireSingleOutEdge(t, store, "caller", basetypes.EdgeReads)
	target := basetypes.ToNodeFromID(resolved.To)
	assert.Equal(t, "example/pkg", target.PkgName)
	assert.Equal(t, basetypes.KindField, target.NodeKind)
	assert.Nil(t, graph_testutil.Node(t, context.Background(), store, resolved.To))
}

// TestResolveSyntheticUnresolvedInheritsScopeWhenPkgNameMissing verifies scope propagation for hollow callers.
func TestResolveSyntheticUnresolvedInheritsRepoPrefixWhenPkgNameMissing(t *testing.T) {
	store := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace-a", "repo-a", ".")
	require.NoError(t, err)
	caller := canonicalScopedNode(&basetypes.Node{
		ID: "caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "repo/caller.go", RepoPrefix: "repo-a", WorkspaceID: "workspace-a",
		ProjectID: ".", ScopeID: scopeID, Language: basetypes.LanguageGo,
	})
	require.NoError(t, store.AddNodeContext(context.Background(), caller))
	edge := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindField, Name: "dynamicField", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeReads,
	}
	store.AddEdgeContext(context.Background(), edge)
	count := mustResolveAll(t, New(store))
	require.Equal(t, 1, count)
	target := basetypes.ToNodeFromID(requireSingleOutEdge(t, store, caller.ID, basetypes.EdgeReads).To)
	assert.Equal(t, "repo-a", target.PkgName)
	assert.Equal(t, scopeID, target.ScopeID)
}

// TestResolveSyntheticUnresolvedInheritsSourceFilePkgName verifies file context is used when caller node is absent.
func TestResolveSyntheticUnresolvedInheritsSourceFilePkgName(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID: "file", Kind: basetypes.KindFile, Name: "caller.go",
		FilePath: "pkg/caller.go", PkgName: "file/pkg", Language: basetypes.LanguageGo,
	})
	edge := &basetypes.Edge{
		From: "missing_caller", SourceFile: "pkg/caller.go",
		To:   basetypes.ToNode{NodeKind: basetypes.KindField, Name: "dynamicField", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeReads,
	}
	store.AddEdgeContext(context.Background(), edge)
	count := mustResolveAll(t, New(store))
	require.Equal(t, 1, count)
	target := basetypes.ToNodeFromID(requireSingleOutEdge(t, store, "missing_caller", basetypes.EdgeReads).To)
	assert.Equal(t, "file/pkg", target.PkgName)
}

// TestResolveSyntheticUnresolvedDoesNotReuseAmbiguousRealNode verifies synthetic fallback does not bind arbitrary same-name nodes.
func TestResolveSyntheticUnresolvedDoesNotReuseAmbiguousRealNode(t *testing.T) {
	store := graph_memory.New()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "cmd/caller.go", PkgName: "cmd"},
			{ID: "field_a", Kind: basetypes.KindField, Name: "shared", FilePath: "pkg/a.go", PkgName: "pkg/a"},
			{ID: "field_b", Kind: basetypes.KindField, Name: "shared", FilePath: "pkg/b.go", PkgName: "pkg/b"},
		},
		[]*basetypes.Edge{{
			From: "caller",
			To:   basetypes.ToNode{NodeKind: basetypes.KindField, Name: "shared", IsResolved: false}.ToNodeID(),
			Kind: basetypes.EdgeReads,
		}},
	)
	count := mustResolveAll(t, New(store))
	require.Equal(t, 1, count)
	resolved := requireSingleOutEdge(t, store, "caller", basetypes.EdgeReads)
	assert.NotEqual(t, "field_a", resolved.To)
	assert.NotEqual(t, "field_b", resolved.To)
	assert.Equal(t, 2, resolved.Meta[basetypes.MetaCandidateCount])
	assert.Equal(t, basetypes.ResolverReasonAmbiguousFallback, resolved.Meta[basetypes.MetaResolverReason])
	target := basetypes.ToNodeFromID(resolved.To)
	assert.Equal(t, "cmd", target.PkgName)
}

// TestResolveSyntheticTypeRelationInheritsPkgName verifies unresolved type relations get typed synthetic placeholders.
func TestResolveSyntheticTypeRelationInheritsPkgName(t *testing.T) {
	tests := []struct {
		name     string
		edgeKind basetypes.EdgeKind
		wantKind basetypes.NodeKind
	}{
		{name: "extends type", edgeKind: basetypes.EdgeExtends, wantKind: basetypes.KindType},
		{name: "implements interface", edgeKind: basetypes.EdgeImplements, wantKind: basetypes.KindInterface},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := graph_memory.New()
			store.AddNodeContext(context.Background(), &basetypes.Node{
				ID: "child", Kind: basetypes.KindType, Name: "Child",
				FilePath: "pkg/child.go", PkgName: "pkg",
			})
			store.AddEdgeContext(context.Background(), &basetypes.Edge{
				From: "child",
				To:   basetypes.ToNode{Name: "Parent", IsResolved: false}.ToNodeID(),
				Kind: test.edgeKind,
			})
			count := mustResolveAll(t, New(store))
			require.Equal(t, 1, count)
			resolved := requireSingleOutEdge(t, store, "child", test.edgeKind)
			target := basetypes.ToNodeFromID(resolved.To)
			assert.Equal(t, "pkg", target.PkgName)
			assert.Equal(t, test.wantKind, target.NodeKind)
			assert.False(t, target.IsResolved)
			assert.Equal(t, basetypes.OriginSpeculative, resolved.Origin)
			assert.Equal(t, true, resolved.Meta[basetypes.MetaSynthetic])
			assert.Equal(t, basetypes.ResolverReasonUnresolvedTarget, resolved.Meta[basetypes.MetaResolverReason])
			assert.Nil(t, graph_testutil.Node(t, context.Background(), store, resolved.To))
		})
	}
}
func requireSingleOutEdge(t *testing.T, store *graph_memory.Graph, from string, kind basetypes.EdgeKind) *basetypes.Edge {
	t.Helper()
	var matched *basetypes.Edge
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), store, from) {
		if edge == nil || edge.Kind != kind {
			continue
		}
		require.Nil(t, matched)
		matched = edge
	}
	require.NotNil(t, matched)
	return matched
}
