package calltarget

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// contextReuseFixture builds isolated inline facts shared by cache tests and benchmarks.
func contextReuseFixture(t testing.TB, count int) (*graph_memory.Graph, *basetypes.Node, *basetypes.Node) {
	t.Helper()
	g := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
	require.NoError(t, g.AddNodeContext(t.Context(), caller))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	bindings := make([]basetypes.LexicalBindingFact, count)
	for i := range bindings {
		bindings[i] = basetypes.LexicalBindingFact{Name: fmt.Sprintf("v%d", i), Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at}
	}
	addLexicalFile(t, g, caller, bindings)
	nodes, err := g.AllNodesContext(t.Context())
	require.NoError(t, err)
	for _, node := range nodes {
		if node.Kind == basetypes.KindFile {
			return g, caller, graph_store.CloneNode(node)
		}
	}
	t.Fatal("missing lexical file")
	return nil, nil, nil
}

// TestResolverContextReuseKeepsMutableStateFresh checks payload reuse without sharing graph state.
func TestResolverContextReuseKeepsMutableStateFresh(t *testing.T) {
	g, caller, file := contextReuseFixture(t, 4)
	r := New(g)
	build := func() *ResolverContext {
		ctx, err := r.buildResolverContextInSession(t.Context())
		require.NoError(t, err)
		return ctx
	}
	key := importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}
	a, b := build(), build()
	require.NotSame(t, a.lexical.files[key], b.lexical.files[key])
	release := r.ReuseLexicalSnapshots()
	t.Cleanup(release)
	a, b = build(), build()
	require.Same(t, a.lexical.files[key], b.lexical.files[key])
	a.nodeByID[caller.ID].Name = "mutated snapshot"
	a.filteredKeys[basetypes.EdgeKey{}] = struct{}{}
	c := build()
	require.Equal(t, "Caller", c.nodeByID[caller.ID].Name)
	require.Empty(t, c.filteredKeys)
	require.Equal(t, basetypes.LexicalBound, c.lexical.files[key].Lookup("v0", basetypes.LexicalPosition{Line: 3, Column: 1}).State)
	// The same file ID with changed bytes must invalidate the decoded index.
	wire := file.Meta[basetypes.MetaLexicalSnapshot].(string)
	file.Meta[basetypes.MetaLexicalSnapshot] = wire + " "
	require.NoError(t, g.AddNodeContext(t.Context(), file))
	c = build()
	require.NotSame(t, b.lexical.files[key], c.lexical.files[key])
	file.Meta[basetypes.MetaLexicalSnapshot] = "{"
	require.NoError(t, g.AddNodeContext(t.Context(), file))
	_, err := r.buildResolverContextInSession(t.Context())
	require.ErrorContains(t, err, caller.FilePath)
	delete(file.Meta, basetypes.MetaLexicalSnapshot)
	require.NoError(t, g.AddNodeContext(t.Context(), file))
	c = build()
	require.Nil(t, c.lexical.files[key])
	require.Empty(t, r.lexicalReuse.decoded)
	file.Meta[basetypes.MetaLexicalSnapshot] = wire
	require.NoError(t, g.AddNodeContext(t.Context(), file))
	build()
	_, _, err = g.RemoveNodesByIDContext(t.Context(), []string{file.ID})
	require.NoError(t, err)
	build()
	require.Empty(t, r.lexicalReuse.decoded)
	release()
	release()
	require.Zero(t, r.lexicalReuse.users)
	require.Nil(t, r.lexicalReuse.decoded)
}

// TestPendingContextReuseRefreshesGraph checks cross-batch graph changes and exact wire validation.
func TestPendingContextReuseRefreshesGraph(t *testing.T) {
	g, caller, file := contextReuseFixture(t, 3)
	r := New(g)
	release := r.ReuseLexicalSnapshots()
	t.Cleanup(release)
	first, err := r.buildResolverContextInSession(t.Context())
	require.NoError(t, err)
	second, err := r.buildPendingResolverContext(t.Context())
	require.NoError(t, err)
	require.Same(t, first.lexical.decoded[file.ID].index, second.lexical.decoded[file.ID].index)
	require.NotEmpty(t, first.lexical.callables)
	require.NotEmpty(t, first.lexical.packages)
	require.Empty(t, second.lexical.callables)
	require.Empty(t, second.lexical.packages)
	require.Empty(t, second.lexical.phpFunctions)
	require.Equal(t, first.lexical.files, second.lexical.files)
	added := builtinBoundaryNode(t, "Added", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
	require.NoError(t, g.AddNodeContext(t.Context(), added))
	third, err := r.buildPendingResolverContext(t.Context())
	require.NoError(t, err)
	require.Contains(t, third.nodeByID, added.ID)
	require.NotContains(t, second.nodeByID, added.ID)
	require.Equal(t, caller.Name, third.nodeByID[caller.ID].Name)
	file.Meta[basetypes.MetaLexicalSnapshot] = "{"
	require.NoError(t, g.AddNodeContext(t.Context(), file))
	_, err = r.buildPendingResolverContext(t.Context())
	require.ErrorContains(t, err, caller.FilePath)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = r.buildPendingResolverContext(cancelled)
	require.ErrorIs(t, err, context.Canceled)
	release()
	require.Nil(t, r.lexicalReuse.decoded)
}

// TestPendingContextCallsiteOrderMatchesFull checks the exact consumed order across fresh graph reads.
func TestPendingContextCallsiteOrderMatchesFull(t *testing.T) {
	g, caller, _ := contextReuseFixture(t, 2)
	caller.UnitID = "test-unit"
	caller.Meta = map[string]any{basetypes.MetaMemoryLocation: "test-object", basetypes.MetaValueAccess: basetypes.ValueAccessBind}
	require.NoError(t, g.AddNodeContext(t.Context(), caller))
	ownership := &basetypes.Edge{From: caller.ID, To: caller.ID, Kind: basetypes.EdgeDefines, Origin: basetypes.OriginASTResolved}
	require.NoError(t, g.AddEdgeContext(t.Context(), ownership))
	for _, line := range []int{20, 2, 10} {
		for _, kind := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeValueFlow} {
			edge := &basetypes.Edge{From: caller.ID, To: caller.ID, Kind: kind, SourceFile: caller.FilePath, Line: line, SourceCol: 1, Origin: basetypes.OriginASTResolved}
			require.NoError(t, g.AddEdgeContext(t.Context(), edge))
		}
	}
	r := New(g)
	for range 2 {
		pending, err := r.buildPendingResolverContext(t.Context())
		require.NoError(t, err)
		full, err := buildResolverContext(t.Context(), g)
		require.NoError(t, err)
		require.Equal(t, full.callsBySite, pending.callsBySite)
		require.Equal(t, full.nodesByName, pending.nodesByName)
		require.ElementsMatch(t, full.edges, pending.edges)
		require.Len(t, pending.outEdgesByNode, len(full.outEdgesByNode))
		for id, edges := range full.outEdgesByNode {
			// Purpose-specific consumers may order a subsequence; every context still retains the same edge membership.
			require.ElementsMatch(t, edges, pending.outEdgesByNode[id])
		}
		require.Equal(t, []*basetypes.Edge{ownership}, pending.inEdgesByNode[caller.ID])
		require.Greater(t, len(full.inEdgesByNode[caller.ID]), len(pending.inEdgesByNode[caller.ID]))
		require.NotEmpty(t, full.nodesByUnitAndName)
		require.NotEmpty(t, full.referencesByObject)
		require.Empty(t, pending.nodesByUnitAndName)
		require.Empty(t, pending.referencesByObject)
	}
}

// TestResolverContextReuseSeparatesScopes checks same-path files and current package environments.
func TestResolverContextReuseSeparatesScopes(t *testing.T) {
	g, caller, file := contextReuseFixture(t, 1)
	other := graph_store.CloneNode(caller)
	other.ProjectID = "other"
	var err error
	other.ScopeID, err = scope.BuildScopeID(other.WorkspaceID, other.RepoPrefix, other.ProjectID)
	require.NoError(t, err)
	other.InitNodeID()
	require.NoError(t, g.AddNodeContext(t.Context(), other))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, g, other, []basetypes.LexicalBindingFact{{Name: "other", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	r := New(g)
	release := r.ReuseLexicalSnapshots()
	defer release()
	for range 2 {
		ctx, err := r.buildResolverContextInSession(t.Context())
		require.NoError(t, err)
		first := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}]
		second := ctx.lexical.files[importBindingFileKey{scopeID: other.ScopeID, filePath: other.FilePath}]
		require.Equal(t, basetypes.LexicalBound, first.Lookup("v0", at).State)
		require.Equal(t, basetypes.LexicalAbsent, second.Lookup("v0", at).State)
		require.Equal(t, basetypes.LexicalBound, second.Lookup("other", at).State)
		require.Contains(t, r.lexicalReuse.decoded, file.ID)
	}
}

// TestResolverContextReuseLifetime checks nested leases, cancellation and concurrent builds.
func TestResolverContextReuseLifetime(t *testing.T) {
	g, _, _ := contextReuseFixture(t, 3)
	r := New(g)
	first, second := r.ReuseLexicalSnapshots(), r.ReuseLexicalSnapshots()
	t.Cleanup(first)
	t.Cleanup(second)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := r.buildResolverContextInSession(t.Context())
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	first()
	require.Equal(t, 1, r.lexicalReuse.users)
	require.NotEmpty(t, r.lexicalReuse.decoded)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := r.buildResolverContextInSession(cancelled)
	require.ErrorIs(t, err, context.Canceled)
	second()
	require.Nil(t, r.lexicalReuse.decoded)
}

// TestContextCallsiteSubsequenceMatchesLegacySort checks stable ordering, including tied keys.
func TestContextCallsiteSubsequenceMatchesLegacySort(t *testing.T) {
	edges := edgeOrderFixture(500)
	edges = append(edges, nil, edges[0], &basetypes.Edge{From: edges[0].From, To: edges[0].To, Kind: edges[0].Kind, SourceFile: edges[0].SourceFile, Line: edges[0].Line})
	want := buildCallsiteIndex(edges)
	for _, bucket := range want {
		sortResolverEdges(bucket)
	}
	ordered := slices.Clone(edges)
	sortResolverEdges(ordered)
	got := buildCallsiteIndex(ordered)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("callsite order differs from legacy per-bucket sorting")
	}
}

// BenchmarkResolverContextReuse measures full fresh-context construction with and without reuse.
func BenchmarkResolverContextReuse(b *testing.B) {
	for _, reuse := range []bool{false, true} {
		b.Run(fmt.Sprintf("reuse=%t", reuse), func(b *testing.B) {
			g, _, _ := contextReuseFixture(b, 2000)
			r := New(g)
			if reuse {
				release := r.ReuseLexicalSnapshots()
				b.Cleanup(release)
			}
			_, err := r.buildResolverContextInSession(b.Context())
			require.NoError(b, err)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				_, err := r.buildResolverContextInSession(b.Context())
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
