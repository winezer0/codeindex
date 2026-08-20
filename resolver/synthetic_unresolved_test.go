package resolver

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveSyntheticUnresolvedMarksLowConfidence verifies dynamic fallback metadata.
func TestResolveSyntheticUnresolvedMarksLowConfidence(t *testing.T) {
	tests := []struct {
		name     string
		edgeKind basetypes.EdgeKind
		nodeKind basetypes.NodeKind
	}{
		{name: "field read", edgeKind: basetypes.EdgeReads, nodeKind: basetypes.KindField},
		{name: "argument target", edgeKind: basetypes.EdgeArgOf, nodeKind: basetypes.KindFunction},
		{name: "annotation", edgeKind: basetypes.EdgeAnnotated, nodeKind: basetypes.KindType},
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
			assert.Equal(t, ConfidenceDynamicFallback, edge.Confidence)
			assert.Equal(t, basetypes.OriginASTInferred, edge.Origin)
			assert.Equal(t, true, edge.Meta[basetypes.MetaSynthetic])
			assert.Equal(t, true, edge.Meta[basetypes.MetaSpeculative])
			assert.Equal(t, basetypes.ResolverReasonCrossFileOrDynamic, edge.Meta[basetypes.MetaResolverReason])
			node := requireSyntheticNode(t, store, edge.To)
			assert.Equal(t, test.nodeKind, node.Kind)
			assert.Equal(t, true, node.Meta[basetypes.MetaSpeculative])
			assert.Equal(t, basetypes.ResolverReasonCrossFileOrDynamic, node.Meta[basetypes.MetaResolverReason])
		})
	}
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
	target := basetypes.ParseUnifiedNodeID(resolved.To)
	assert.Equal(t, "example/pkg", target.PkgName)
	assert.Equal(t, basetypes.KindField, target.NodeKind)
	node := requireSyntheticNode(t, store, resolved.To)
	assert.Equal(t, "example/pkg", node.PkgName)
}

// TestResolveSyntheticUnresolvedInheritsScopeWhenPkgNameMissing verifies scope propagation for hollow callers.
func TestResolveSyntheticUnresolvedInheritsRepoPrefixWhenPkgNameMissing(t *testing.T) {
	store := graph_memory.New()
	scopeID, err := scope.BuildScopeID("workspace-a", "repository-a", ".")
	require.NoError(t, err)
	caller := &basetypes.Node{
		ID: "caller", Kind: basetypes.KindFunction, Name: "caller",
		FilePath: "repo/caller.go", RepoPrefix: "repo-a", WorkspaceID: "workspace-a",
		RepositoryID: "repository-a", ProjectID: ".", ScopeID: scopeID, Language: basetypes.LanguageGo,
	}
	require.NoError(t, store.AddNodeContext(context.Background(), caller))
	edge := &basetypes.Edge{
		From: "caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindField, Name: "dynamicField", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeReads,
	}
	store.AddEdgeContext(context.Background(), edge)

	count := mustResolveAll(t, New(store))

	require.Equal(t, 1, count)
	target := basetypes.ParseUnifiedNodeID(requireSingleOutEdge(t, store, "caller", basetypes.EdgeReads).To)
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
	target := basetypes.ParseUnifiedNodeID(requireSingleOutEdge(t, store, "missing_caller", basetypes.EdgeReads).To)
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
	target := basetypes.ParseUnifiedNodeID(resolved.To)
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
			target := basetypes.ParseUnifiedNodeID(resolved.To)
			assert.Equal(t, "pkg", target.PkgName)
			assert.Equal(t, test.wantKind, target.NodeKind)
			node := requireSyntheticNode(t, store, resolved.To)
			assert.Equal(t, test.wantKind, node.Kind)
			assert.Equal(t, "pkg", node.PkgName)
		})
	}
}

func requireSyntheticNode(t *testing.T, store *graph_memory.Graph, id string) *basetypes.Node {
	t.Helper()
	node := graph_testutil.Node(t, context.Background(), store, id)
	require.NotNil(t, node)
	return node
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
