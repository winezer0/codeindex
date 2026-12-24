package routemap

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	externalroutemap "github.com/emm5317/routemap"
	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/precontext/moduleindex"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestRouteMapFactRejectsUnscopedSources verifies invalid registrations cannot borrow a source position.
func TestRouteMapFactRejectsUnscopedSources(t *testing.T) {
	root := t.TempDir()
	valid := Options{RepositoryRoot: root, ProjectIDForRelPath: func(string, string) string { return "." },
		ScopeIDForProject: func(string) (string, error) { return scope.BuildScopeID("workspace", "repo", ".") }}
	route := externalroutemap.Route{Path: "/exec", File: "routes.go", Line: 12}
	for _, test := range []struct {
		name    string
		options Options
		route   externalroutemap.Route
	}{
		{"missing source", valid, externalroutemap.Route{Path: "/exec"}},
		{"outside repository", valid, externalroutemap.Route{Path: "/exec", File: "../outside.go"}},
		{"missing callbacks", Options{RepositoryRoot: root}, route},
		{"scope error", Options{RepositoryRoot: root, ProjectIDForRelPath: valid.ProjectIDForRelPath,
			ScopeIDForProject: func(string) (string, error) { return "", errors.New("scope unavailable") }}, route},
	} {
		t.Run(test.name, func(t *testing.T) {
			nodes, edges, ok := routeMapFact(test.options, root, newRouteMapSnapshot(nil), test.route)
			require.False(t, ok)
			require.Nil(t, nodes)
			require.Nil(t, edges)
		})
	}
	nodes, edges, ok := routeMapFact(valid, root, newRouteMapSnapshot(nil), route)
	require.True(t, ok)
	require.Empty(t, edges)
	require.Equal(t, "ANY", nodes[0].Meta[basetypes.MetaHTTPMethod])
	require.Equal(t, basetypes.RouterResolutionCandidate, nodes[0].Meta[basetypes.MetaRouterResolutionState])
	require.Zero(t, nodes[0].StartCol)
	require.Zero(t, nodes[1].StartCol)
}

// TestRouteMapScopedAmbiguityIsStable verifies repeated observations never resolve a conflicting registration.
func TestRouteMapScopedAmbiguityIsStable(t *testing.T) {
	first := &basetypes.Node{ID: "first", StartCol: 3}
	second := &basetypes.Node{ID: "second", StartCol: 15}
	for _, order := range [][]*basetypes.Node{{first, second, first}, {second, first, second}} {
		index := map[string]*basetypes.Node{}
		for _, node := range order {
			indexUniqueRouteMapNode(index, "registration", node)
		}
		require.Contains(t, index, "registration")
		require.Nil(t, index["registration"])
	}
	index := map[string]*basetypes.Node{}
	indexUniqueRouteMapNode(index, "registration", first)
	indexUniqueRouteMapNode(index, "registration", first)
	require.Same(t, first, index["registration"])
	snapshot := newRouteMapSnapshot([]*basetypes.Node{nil, {Kind: basetypes.KindFunction, Name: "handler", ProjectID: "other"}})
	snapshot.add([]*basetypes.Node{nil, {Kind: basetypes.KindFunction, Name: "handler", ProjectID: "."}})
	require.NotNil(t, snapshot.findHandler("pkg.handler", "."))
	snapshot.add([]*basetypes.Node{{Kind: basetypes.KindMethod, Name: "handler", ProjectID: "."}})
	require.Nil(t, snapshot.findHandler("pkg.handler", "."))
	require.Nil(t, routeMapHandlers("  "))
	require.Equal(t, []string{"Auth"}, routeMapMiddleware([]externalroutemap.MiddlewareRef{{}, {Name: " Auth "}}))
}

type routeMapFailingGraph struct {
	graph_store.ContextGraphWriter
	readError  error
	writeError error
}

// AllNodesContext injects snapshot failures without changing storage behavior.
func (g routeMapFailingGraph) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if g.readError != nil {
		return nil, g.readError
	}
	return g.ContextGraphWriter.AllNodesContext(ctx)
}

// AddBatchContext injects materialization failures after real extraction.
func (g routeMapFailingGraph) AddBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if g.writeError != nil {
		return g.writeError
	}
	return g.ContextGraphWriter.AddBatchContext(ctx, nodes, edges)
}

// TestEnrichRealModuleAndFailures exercises extraction, scope filtering and cancellation with the shared Go fixture.
func TestEnrichRealModuleAndFailures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping external Go route extraction on the shared easy/go module")
	}
	root, err := testfixture.Path("easy/go")
	require.NoError(t, err)
	projects := projectindex.New()
	require.NoError(t, projects.ScanRepo(root))
	modules, err := moduleindex.Scan(projects)
	require.NoError(t, err)
	absRoot, err := filepath.Abs(root)
	require.NoError(t, err)
	require.Equal(t, []string{absRoot}, routeMapModuleRoots(modules, []string{"main.go", "cmd_exec/command.go"}))
	require.Empty(t, routeMapModuleRoots(nil, []string{"main.go"}))
	require.Empty(t, routeMapModuleRoots(moduleindex.New(), []string{"main.go"}))
	// The provider loads the fixture's own module, outside the test workspace.
	t.Setenv("GOWORK", "off")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	options := Options{Graph: graph_memory.New(), ModuleIndex: modules, RepositoryRoot: root, RelativePaths: []string{"main.go"},
		RepoPrefix: "repo", WorkspaceID: "workspace", RouteMapMode: "force", Logger: logger,
		ProjectIDForRelPath: func(string, string) string { return "." },
		ScopeIDForProject:   func(string) (string, error) { return scope.BuildScopeID("workspace", "repo", ".") }}
	require.NoError(t, Enrich(t.Context(), Options{}))
	require.NoError(t, Enrich(t.Context(), Options{Graph: options.Graph, ModuleIndex: moduleindex.New()}))
	off := options
	off.RouteMapMode = "off"
	require.NoError(t, Enrich(t.Context(), off))
	failed := options
	failed.Graph = routeMapFailingGraph{ContextGraphWriter: options.Graph, readError: errors.New("snapshot unavailable")}
	require.NoError(t, Enrich(t.Context(), failed))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, Enrich(ctx, failed), context.Canceled)
	require.ErrorIs(t, routeMapNonBlockingError(ctx, logger, "canceled", errors.New("read failed")), context.Canceled)
	require.NoError(t, routeMapNonBlockingError(t.Context(), nil, "ignored", errors.New("read failed")))
	require.NoError(t, Enrich(t.Context(), options))
	nodes, err := options.Graph.AllNodesContext(t.Context())
	require.NoError(t, err)
	var routes []string
	for _, node := range nodes {
		if node.Kind == basetypes.KindEvent {
			routes = append(routes, node.Name)
			require.Equal(t, "main.go", node.FilePath)
			require.Equal(t, 8, node.StartLine)
			require.Zero(t, node.StartCol, "line-only providers must not invent columns")
		}
	}
	require.Equal(t, []string{"/exec"}, routes)
	failed.Graph = routeMapFailingGraph{ContextGraphWriter: graph_memory.New(), writeError: errors.New("write unavailable")}
	require.NoError(t, Enrich(t.Context(), failed), "optional enrichment logs non-cancellation storage failures")
}
