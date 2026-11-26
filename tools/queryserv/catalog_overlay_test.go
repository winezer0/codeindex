package queryserv

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogOverlayBackendParity exercises public continuation on a merged Memory/SQLite snapshot.
func TestCatalogOverlayBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "overlay.sqlite"))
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
			nodes := make([]*basetypes.Node, 0, 6)
			for _, name := range []string{"alpha", "delta", "foxtrot", "beta", "charlie", "echo"} {
				nodes = append(nodes, &basetypes.Node{Name: name, Kind: basetypes.KindLocal, Language: "go", FilePath: "flow.go", PkgName: "sample"})
			}
			applyQuerySQLiteScope(t, nodes, nil)
			if err := store.AddBatchContext(t.Context(), nodes[:3], nil); err != nil {
				t.Fatal(err)
			}
			revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			duplicate := *nodes[0]
			duplicate.Name, duplicate.FilePath = "must-not-replace", "foreign.go"
			facts := &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: append([]*basetypes.Node{&duplicate}, nodes[3:]...)}
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: facts})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			summary, err := service.GetFileSummary(t.Context(), toolscontract.FileSummaryRequest{FilePath: "flow.go"})
			if err != nil || len(summary.Symbols) != len(nodes) {
				t.Fatalf("enriched file summary=%+v error=%v", summary, err)
			}
			var symbolNames []string
			for _, symbol := range summary.Symbols {
				symbolNames = append(symbolNames, symbol.Name)
			}
			sort.Strings(symbolNames)
			if !reflect.DeepEqual(symbolNames, []string{"alpha", "beta", "charlie", "delta", "echo", "foxtrot"}) {
				t.Fatalf("enriched file symbols=%v", symbolNames)
			}
			sort.Slice(nodes, func(i, j int) bool { return graph_store.NodeQueryLess(nodes[i], nodes[j]) })
			ids := make([]string, 0, len(nodes))
			for _, node := range nodes {
				ids = append(ids, node.ID)
			}
			want, err := service.GetNodes(t.Context(), toolscontract.NodeBatchRequest{IDs: ids})
			if err != nil || len(want.MissingIDs) != 0 {
				t.Fatalf("batch=%+v error=%v", want, err)
			}
			var got []toolscontract.NodeInfo
			request := toolscontract.NodeCatalogRequest{FilePaths: []string{"flow.go"}, CatalogPage: toolscontract.CatalogPage{Limit: 1}}
			for {
				page, err := service.QueryNodes(t.Context(), request)
				if err != nil || page.SnapshotIdentity != want.SnapshotIdentity {
					t.Fatalf("page=%+v error=%v", page, err)
				}
				got = append(got, page.Nodes...)
				if !page.Truncated {
					break
				}
				if page.NextOffset != len(got) {
					t.Fatalf("offset=%d after %d nodes", page.NextOffset, len(got))
				}
				request.Offset, request.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
			}
			if !reflect.DeepEqual(got, want.Nodes) {
				t.Fatalf("catalog=%+v batch=%+v", got, want.Nodes)
			}
			for _, node := range got {
				if node.Name == "must-not-replace" || node.FilePath != "flow.go" {
					t.Fatalf("overlay changed base identity: %+v", node)
				}
			}
			facts.Nodes = facts.Nodes[1:]
			other, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: facts})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := other.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			_, err = other.QueryNodes(t.Context(), request)
			if !errors.Is(err, toolscontract.ErrRevisionMismatch) {
				t.Fatalf("cross-overlay continuation=%v", err)
			}
		})
	}
}

// TestCatalogTextOverlayBackendParity keeps text rank and literal filtering stable across pages.
func TestCatalogTextOverlayBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "text.sqlite"))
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
				{Name: "needle", QualName: "z.needle"},
				{Name: "other", QualName: "needle"},
				{Name: "needleSuffix", QualName: "z.prefix"},
				{Name: "qualifiedPrefix", QualName: "needle.member"},
				{Name: "fileMatch", QualName: "a.file", FilePath: "needle/path-only.go"},
				{Name: "xneedle", QualName: "a.substring"},
			}
			for _, node := range nodes {
				node.Kind, node.Language = basetypes.KindFunction, basetypes.LanguageGo
			}
			applyQuerySQLiteScope(t, nodes, nil)
			if err := store.AddBatchContext(t.Context(), []*basetypes.Node{nodes[1], nodes[3], nodes[5]}, nil); err != nil {
				t.Fatal(err)
			}
			revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			facts := &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: []*basetypes.Node{nodes[0], nodes[2], nodes[4]}}
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: facts})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			request := toolscontract.NodeCatalogRequest{Text: "NEEDLE", CatalogPage: toolscontract.CatalogPage{Limit: 1}}
			for index, want := range nodes {
				request.Offset = index
				page, err := service.QueryNodes(t.Context(), request)
				if err != nil || len(page.Nodes) != 1 || page.Nodes[0].ID != want.ID || page.Truncated != (index+1 < len(nodes)) {
					t.Fatalf("page %d=%+v error=%v want=%s", index, page, err, want.ID)
				}
				request.ExpectedSnapshotIdentity = page.SnapshotIdentity
			}
			for _, query := range []struct {
				text string
				ids  []string
			}{{"PATH-ONLY.GO", []string{nodes[4].ID}}, {"%", []string{}}, {"needle_", []string{}}} {
				page, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{Text: query.text})
				if err != nil || !reflect.DeepEqual(catalogNodeIDs(page.Nodes), query.ids) {
					t.Fatalf("text=%q page=%+v error=%v", query.text, page, err)
				}
			}
		})
	}
}
