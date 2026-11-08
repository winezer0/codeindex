package queryserv

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestPublicOverlayEdgeCatalog verifies native Memory/SQLite pages and context share the same facts.
func TestPublicOverlayEdgeCatalog(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "overlay-edges.sqlite"))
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
			nodes := []*basetypes.Node{
				{ID: "a", Name: "a", Kind: basetypes.KindFunction, FilePath: "sample.go"},
				{ID: "b", Name: "b", Kind: basetypes.KindFunction, FilePath: "sample.go"},
			}
			var stored []*basetypes.Edge
			for _, line := range []int{10, 2} {
				stored = append(stored, &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "sample.go", Line: line, Origin: basetypes.OriginASTInferred})
			}
			extra := []*basetypes.Edge{
				{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "sample.go", Line: 3, Origin: basetypes.OriginASTInferred},
				{From: "a", To: "b", Kind: basetypes.EdgeCalls, SourceFile: "sample.go", Line: 2, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaCandidate: true}},
			}
			applyQuerySQLiteScope(t, nodes, stored)
			for _, edge := range extra {
				edge.From, edge.To = nodes[0].ID, nodes[1].ID
			}
			if err := store.AddBatchContext(t.Context(), nodes, stored); err != nil {
				t.Fatal(err)
			}
			revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Edges: extra}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			request := toolscontract.EdgeCatalogRequest{Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, FromIDs: []string{nodes[0].ID}, CatalogPage: toolscontract.CatalogPage{Limit: 1}}
			var signatures []string
			for {
				page, err := service.QueryEdges(t.Context(), request)
				if err != nil {
					t.Fatal(err)
				}
				for _, edge := range page.Edges {
					signatures = append(signatures, fmt.Sprintf("%d:%t", edge.Line, edge.Candidate))
				}
				if !page.Truncated {
					break
				}
				request.Offset, request.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
			}
			if !reflect.DeepEqual(signatures, []string{"2:true", "3:false", "10:false"}) {
				t.Fatalf("signatures=%v", signatures)
			}
			context, err := service.QueryGraphContext(t.Context(), toolscontract.GraphContextRequest{RootID: nodes[0].ID, ExpectedSnapshotIdentity: request.ExpectedSnapshotIdentity})
			if err != nil || len(context.Edges) != 3 || context.SnapshotIdentity != request.ExpectedSnapshotIdentity {
				t.Fatalf("context edges=%d error=%v", len(context.Edges), err)
			}
			base, err := store.GetOutEdgesContext(t.Context(), nodes[0].ID)
			if err != nil || len(base) != 2 {
				t.Fatalf("base=%v error=%v", base, err)
			}
		})
	}
}
