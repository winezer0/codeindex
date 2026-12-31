package queryserv

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type fullScanRouteReader struct {
	graph_store.ContextReader
	graph_store.ScopedImportBindingReader
}

// TestRouteNameMatchesRetainsAmbiguityAcrossBatches protects large middleware catalogs.
func TestRouteNameMatchesRetainsAmbiguityAcrossBatches(t *testing.T) {
	db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "route-names.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	registerQuerySQLiteContract(t, db)
	names := make([]string, routeReferenceLookupBatchSize+1)
	for index := range names {
		names[index] = fmt.Sprintf("hook%05d", index)
	}
	first := &basetypes.Node{ID: "one", Kind: basetypes.KindVariable, Name: "one", QualName: names[len(names)-1], FilePath: "one.go"}
	second := &basetypes.Node{ID: "two", Kind: basetypes.KindVariable, Name: "two", QualName: names[len(names)-1], FilePath: "two.go"}
	nodes := []*basetypes.Node{first, second}
	applyQuerySQLiteScope(t, nodes, nil)
	require.NoError(t, db.AddBatchContext(t.Context(), nodes, nil))
	matches, err := readRouteNameMatches(t.Context(), db, names)
	require.NoError(t, err)
	require.Equal(t, []*basetypes.Node{first, second}, matches)
}

// TestRouteSnapshotMatchesFullRead preserves non-callable references and all public route evidence.
func TestRouteSnapshotMatchesFullRead(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "routes.sqlite"))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				registerQuerySQLiteContract(t, db)
				store = db
			}
			route := &basetypes.Node{ID: "route", Kind: basetypes.KindEvent, Name: "/r", FilePath: "route.go", Meta: map[string]any{
				basetypes.MetaEventKind:          basetypes.EventKindRoute,
				basetypes.MetaRouteMiddlewares:   []string{"auth", "pkg.Check", "field"},
				basetypes.MetaRouterCandidateIDs: []string{"field", "handler"},
				basetypes.MetaRouterDiagnostics:  []string{basetypes.RouterDiagnosticAmbiguousHandler},
			}}
			handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, FilePath: "route.go"}
			variable := &basetypes.Node{ID: "variable", Kind: basetypes.KindVariable, Name: "auth", FilePath: "route.go"}
			parameter := &basetypes.Node{ID: "parameter", Kind: basetypes.KindParam, QualName: "pkg.Check", FilePath: "route.go", Meta: map[string]any{basetypes.MetaPosition: 2}}
			field := &basetypes.Node{ID: "field", Kind: basetypes.KindField, FilePath: "route.go"}
			unrelated := &basetypes.Node{ID: "unrelated", Kind: basetypes.KindLocal, FilePath: "unrelated.go"}
			nodes := []*basetypes.Node{route, handler, variable, parameter, field, unrelated}
			applyQuerySQLiteScope(t, nodes, nil)
			route.Meta[basetypes.MetaRouteMiddlewares] = []string{"auth", "pkg.Check", field.ID}
			route.Meta[basetypes.MetaRouterCandidateIDs] = []string{field.ID, handler.ID}
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{
				{From: handler.ID, To: route.ID, Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved},
			}))
			reader := store.(graph_store.ContextReader)
			optimized, err := NewService(reader)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, optimized.CloseSourceOperations()) })
			baseline, err := NewService(fullScanRouteReader{reader, store.(graph_store.ScopedImportBindingReader)})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, baseline.CloseSourceOperations()) })
			request := toolscontract.RouteQueryRequest{Paths: []string{"route.go"}, Limit: 1}
			want, err := baseline.QueryRoutes(t.Context(), request)
			require.NoError(t, err)
			got, err := optimized.QueryRoutes(t.Context(), request)
			require.NoError(t, err)
			wantJSON, err := json.Marshal(want)
			require.NoError(t, err)
			gotJSON, err := json.Marshal(got)
			require.NoError(t, err)
			require.Equal(t, string(wantJSON), string(gotJSON))
			expectedMiddleware := []*basetypes.Node{field, parameter, variable}
			sortNodes(expectedMiddleware)
			expected := make([]toolscontract.NodeInfo, 0, len(expectedMiddleware))
			for _, node := range expectedMiddleware {
				expected = append(expected, nodeInfo(node))
			}
			require.Equal(t, expected, got.Routes[0].Middleware)
			focused, err := readRouteNodes(t.Context(), reader, nil)
			require.NoError(t, err)
			for _, node := range focused {
				require.NotEqual(t, unrelated.ID, node.ID, "unrelated local must not be materialized")
			}
		})
	}
}

// TestRouteSnapshotPropagatesReadFailures covers every focused-read boundary.
func TestRouteSnapshotPropagatesReadFailures(t *testing.T) {
	failure := errors.New("route snapshot read failed")
	for _, test := range []struct {
		name       string
		query      int
		references bool
	}{
		{"base projection", 1, false}, {"middleware name", 2, false},
		{"middleware qualified name", 3, false}, {"explicit references", 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			reader := &catalogCountingReader{Graph: graph_memory.New(), catalogErrorAt: test.query}
			if test.references {
				reader.referencesErr = failure
			} else {
				reader.catalogErr = failure
			}
			require.NoError(t, reader.AddNodeContext(t.Context(), &basetypes.Node{ID: "route", Kind: basetypes.KindEvent, Meta: map[string]any{
				basetypes.MetaEventKind: basetypes.EventKindRoute, basetypes.MetaRouteMiddlewares: []string{"hook"},
			}}))
			_, err := readRouteNodes(t.Context(), reader, nil)
			require.ErrorIs(t, err, failure)
		})
	}
}
