package contracts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// conflictingRouteWriter simulates another committed writer between planning and publication.
type conflictingRouteWriter struct {
	*graph_memory.Graph
	remaining int
	attempts  int
}

// ApplyGraphRewriteContext injects version conflicts while preserving real backend validation.
func (w *conflictingRouteWriter) ApplyGraphRewriteContext(ctx context.Context, rewrite graph_store.GraphRewrite) error {
	w.attempts++
	if w.remaining > 0 {
		w.remaining--
		if err := w.Graph.AddNodeContext(ctx, &basetypes.Node{ID: "concurrent", Kind: basetypes.KindFunction, Name: "Concurrent"}); err != nil {
			return err
		}
	}
	return w.Graph.ApplyGraphRewriteContext(ctx, rewrite)
}

// TestCanonicalizeRoutesRetriesRevisionConflicts verifies fresh planning and a bounded retry limit.
func TestCanonicalizeRoutesRetriesRevisionConflicts(t *testing.T) {
	for _, conflicts := range []int{1, 3} {
		g := &conflictingRouteWriter{Graph: graph_memory.New(), remaining: conflicts}
		for _, id := range []string{"a", "b"} {
			require.NoError(t, g.AddNodeContext(t.Context(), &basetypes.Node{ID: id, Kind: basetypes.KindEvent, Name: "/items", FilePath: "routes.go", StartLine: 1, StartCol: 1, Meta: map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "GET"}}))
		}
		err := CanonicalizeRoutes(t.Context(), g)
		if conflicts == 3 {
			require.ErrorIs(t, err, graph_store.ErrGraphRevisionConflict)
			require.Equal(t, 3, g.attempts)
		} else {
			require.NoError(t, err)
			require.Equal(t, 2, g.attempts)
		}
	}
}

// TestCanonicalizeRoutes verifies both backends preserve endpoints and registration distinctions.
func TestCanonicalizeRoutes(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var g graph_store.ContextGraphWriter = graph_memory.New()
			if backend == "sqlite" {
				s, err := graph_sqlite.Open(":memory:")
				require.NoError(t, err)
				defer s.Close()
				g = s
			}
			scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
			require.NoError(t, err)
			makeNode := func(kind basetypes.NodeKind, name string, line int) *basetypes.Node {
				n := &basetypes.Node{Kind: kind, Name: name, FilePath: "routes.go", StartLine: line, StartCol: 1, Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
				n.InitNodeID()
				return n
			}
			handler := makeNode(basetypes.KindFunction, "Handle", 1)
			legacy := makeNode(basetypes.KindEvent, "/items", 10)
			keep := makeNode(basetypes.KindEvent, "http::GET::/items", 10)
			otherLine := makeNode(basetypes.KindEvent, "/items", 20)
			otherMethod := makeNode(basetypes.KindEvent, "http::POST::/items", 10)
			for _, n := range []*basetypes.Node{legacy, keep, otherLine, otherMethod} {
				n.Meta = map[string]any{basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaHTTPMethod: "GET", basetypes.MetaPath: "/items"}
			}
			otherMethod.Meta[basetypes.MetaHTTPMethod] = "POST"
			legacy.Meta[basetypes.MetaDoc] = "old"
			keep.Meta[basetypes.MetaDoc] = "strong"
			legacy.Meta[basetypes.MetaRouteMiddlewares] = []string{"old"}
			keep.Meta[basetypes.MetaRouteMiddlewares] = []string{"new"}
			keep.Meta[basetypes.MetaContractID] = "http::GET::/items"
			binding := basetypes.ApplyFrameworkBinding(nil, basetypes.NewAuthoritativeRouteBinding("routes.go", 10, "http::GET::/items", legacy.ID, handler.ID))
			require.NoError(t, g.AddBatchContext(t.Context(), []*basetypes.Node{handler, legacy, keep, otherLine, otherMethod}, []*basetypes.Edge{
				{From: handler.ID, To: legacy.ID, Kind: basetypes.EdgeEmits, SourceFile: "routes.go", Line: 10},
				{From: handler.ID, To: keep.ID, Kind: basetypes.EdgeProvides, SourceFile: "routes.go", Line: 10, Meta: binding},
			}))
			require.NoError(t, CanonicalizeRoutes(t.Context(), g))
			require.NoError(t, CanonicalizeRoutes(t.Context(), g))
			nodes, err := g.NodesByKindContext(t.Context(), basetypes.KindEvent)
			require.NoError(t, err)
			require.Len(t, nodes, 3)
			got, err := g.GetNodeContext(t.Context(), keep.ID)
			require.NoError(t, err)
			require.NotNil(t, got)
			require.Equal(t, "strong", got.Meta[basetypes.MetaDoc])
			require.Contains(t, routeMetadataStrings(got.Meta[basetypes.MetaRouterDiagnostics]), routeMetadataConflict)
			require.ElementsMatch(t, []string{"old", "new"}, routeMetadataStrings(got.Meta[basetypes.MetaRouteMiddlewares]))
			edges, err := g.AllEdgesContext(t.Context())
			require.NoError(t, err)
			require.Len(t, edges, 2)
			for _, edge := range edges {
				require.Equal(t, keep.ID, edge.To)
				if edge.Kind == basetypes.EdgeProvides {
					require.Equal(t, keep.ID, edge.Meta[basetypes.MetaFrameworkSourceContractID])
				}
			}
			require.NoError(t, graph_store.AuditGraphContext(t.Context(), g))
		})
	}
}

// TestRouteMetadataMergeAndReferences protects nested evidence, empty lists and exact reference rewrites.
func TestRouteMetadataMergeAndReferences(t *testing.T) {
	meta := map[string]any{"empty": "", "list": []string{}, "nested": map[string]any{"a": "first"}, basetypes.MetaRouterDiagnostics: []any{"existing"}}
	incoming := map[string]any{"empty": "value", "list": []any{"one"}, "nested": map[string]any{"b": "second"}, "new": 1}
	mergeCanonicalRouteMeta(meta, incoming)
	require.Equal(t, "value", meta["empty"])
	require.Equal(t, []string{"one"}, meta["list"])
	require.Equal(t, 1, meta["new"])
	require.Equal(t, map[string]any{"a": "first", "b": "second"}, meta["nested"])
	mergeCanonicalRouteMeta(meta, map[string]any{"empty": "conflict"})
	mergeCanonicalRouteMeta(meta, map[string]any{"empty": "conflict"})
	require.Equal(t, []string{"existing", routeMetadataConflict}, routeMetadataStrings(meta[basetypes.MetaRouterDiagnostics]))
	refs := map[string]any{basetypes.MetaDoc: "old", "nested": map[string]any{basetypes.MetaContractNodeID: "old"}, basetypes.MetaContractBindingCandidates: []any{"old", 2}, "strings": []string{"old"}}
	require.True(t, rewriteRouteMeta(refs, map[string]string{"old": "new"}))
	require.Equal(t, map[string]any{basetypes.MetaDoc: "old", "nested": map[string]any{basetypes.MetaContractNodeID: "new"}, basetypes.MetaContractBindingCandidates: []any{"new", 2}, "strings": []string{"old"}}, refs)
	require.False(t, rewriteRouteMeta(refs, map[string]string{"old": "new"}))
	require.Nil(t, routeMetadataStrings([]any{1}))
	g := graph_memory.New()
	require.Error(t, CanonicalizeRoutes(nil, g))
}

// TestRouteReferencesKeepDescriptiveEvidence verifies typed references and deeply nested containers.
func TestRouteReferencesKeepDescriptiveEvidence(t *testing.T) {
	meta := map[string]any{
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "old", Supports: []basetypes.CandidateSupport{{Reason: "old"}}}},
		"nested":                        []any{[]any{map[string]any{basetypes.MetaContractNodeID: "old", basetypes.MetaDoc: "old"}}},
		"maps":                          []map[string]any{{basetypes.MetaContractNodeID: "old", basetypes.MetaDoc: "old"}},
		"typed":                         map[string]string{basetypes.MetaContractNodeID: "old", basetypes.MetaDoc: "old"},
	}
	require.True(t, rewriteRouteMeta(meta, map[string]string{"old": "new"}))
	evidence := meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)
	require.Equal(t, "new", evidence[0].CandidateID)
	require.Equal(t, "old", evidence[0].Supports[0].Reason)
	require.Equal(t, map[string]any{basetypes.MetaContractNodeID: "new", basetypes.MetaDoc: "old"}, meta["nested"].([]any)[0].([]any)[0])
	require.Equal(t, []map[string]any{{basetypes.MetaContractNodeID: "new", basetypes.MetaDoc: "old"}}, meta["maps"])
	require.Equal(t, map[string]string{basetypes.MetaContractNodeID: "new", basetypes.MetaDoc: "old"}, meta["typed"])
}
