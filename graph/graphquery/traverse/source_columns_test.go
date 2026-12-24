package traverse

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestDerivedRoutePreservesRegistrationColumn keeps registration coordinates independent of handler definitions.
func TestDerivedRoutePreservesRegistrationColumn(t *testing.T) {
	for _, column := range []int{0, 8, 26} {
		source := &basetypes.Edge{SourceFile: "routes.go", Line: 12, SourceCol: column}
		edge := derivedRouteEdge("route", "handler", source)
		require.Equal(t, "routes.go", edge.SourceFile)
		require.Equal(t, 12, edge.Line)
		require.Equal(t, column, edge.SourceCol)
		require.Equal(t, column, source.SourceCol)
	}
}

// TestSourceColumnsSurviveReopenedOverlay preserves distinct same-line occurrences and unknown positions.
func TestSourceColumnsSurviveReopenedOverlay(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite_reopened"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			} = graph_memory.New()
			path := filepath.Join(t.TempDir(), "source-columns.sqlite")
			if backend == "sqlite_reopened" {
				db, err := graph_sqlite.Open(path)
				require.NoError(t, err)
				store = db
			}
			scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
			require.NoError(t, err)
			nodes := []*basetypes.Node{{Kind: basetypes.KindFunction, Name: "caller"}, {Kind: basetypes.KindFunction, Name: "callee"}}
			for _, node := range nodes {
				node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "workspace", "repo", "."
				node.InitNodeID()
			}
			var base, overlay []*basetypes.Edge
			for _, column := range []int{0, 8, 21} {
				edge := &basetypes.Edge{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls,
					SourceFile: "calls.go", Line: 12, SourceCol: column, Origin: basetypes.OriginASTResolved}
				if column == 21 {
					overlay = append(overlay, edge)
				} else {
					base = append(base, edge)
				}
			}
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, base))
			if backend == "sqlite_reopened" {
				require.NoError(t, store.(*graph_sqlite.Store).Close())
				db, err := graph_sqlite.Open(path)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			// An exact overlay observation does not duplicate or replace the base occurrence.
			duplicate := *base[1]
			overlay = append(overlay, &duplicate)
			view, err := NewGraphViewWithFacts(store, EnrichedFactSet{Revision: "columns", Edges: overlay})
			require.NoError(t, err)
			outgoing, err := view.ContextReader().GetOutEdgesContext(t.Context(), nodes[0].ID)
			require.NoError(t, err)
			incoming, err := view.ContextReader().GetInEdgesContext(t.Context(), nodes[1].ID)
			require.NoError(t, err)
			for _, edges := range [][]*basetypes.Edge{outgoing, incoming} {
				var positions []string
				for _, edge := range edges {
					require.Equal(t, nodes[0].ID, edge.From)
					require.Equal(t, nodes[1].ID, edge.To)
					positions = append(positions, fmt.Sprintf("%s:%d:%d", edge.SourceFile, edge.Line, edge.SourceCol))
				}
				require.ElementsMatch(t, []string{"calls.go:12:0", "calls.go:12:8", "calls.go:12:21"}, positions)
			}
			persisted, err := store.GetOutEdgesContext(t.Context(), nodes[0].ID)
			require.NoError(t, err)
			require.ElementsMatch(t, base, persisted)
			require.Zero(t, base[0].SourceCol)
			require.Nil(t, duplicate.Meta, "overlay evidence annotations must not mutate the input")
		})
	}
}
