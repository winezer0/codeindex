package queryserv

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestEdgeCatalogBackendOrder preserves occurrence order across one-item Memory and SQLite pages.
func TestEdgeCatalogBackendOrder(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "edge-order.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				registerQuerySQLiteContract(t, db)
				t.Cleanup(func() {
					if err := db.Close(); err != nil {
						t.Error(err)
					}
				})
				store = db
			}
			nodes := []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction, FilePath: "sample.go"}, {ID: "b", Kind: basetypes.KindFunction, FilePath: "sample.go"}}
			edges := []*basetypes.Edge{}
			for _, line := range []int{10, 2, 1} {
				edges = append(edges, &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "sample.go", Line: line, Origin: basetypes.OriginASTInferred})
			}
			applyQuerySQLiteScope(t, nodes, edges)
			if err := store.AddBatchContext(t.Context(), nodes, edges); err != nil {
				t.Fatal(err)
			}
			service, err := NewService(store)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			request := toolscontract.EdgeCatalogRequest{Text: "  SAMPLE.GO  ", CatalogPage: toolscontract.CatalogPage{Limit: 1}}
			var lines []int
			for {
				page, err := service.QueryEdges(t.Context(), request)
				if err != nil {
					t.Fatal(err)
				}
				for _, edge := range page.Edges {
					lines = append(lines, edge.Line)
				}
				if !page.Truncated {
					break
				}
				request.Offset, request.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
			}
			if !reflect.DeepEqual(lines, []int{1, 2, 10}) {
				t.Fatalf("lines=%v", lines)
			}
		})
	}
}
