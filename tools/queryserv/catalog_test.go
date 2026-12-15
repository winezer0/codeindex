package queryserv

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogBackendParity covers exact batches, filtering, continuation and occurrence preservation.
func TestCatalogBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddNodeContext(context.Context, *basetypes.Node) error
				AddEdgeContext(context.Context, *basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "catalog.sqlite"))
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
				{ID: "a", Name: "alpha", Kind: basetypes.KindFunction, Language: "go", FilePath: "a.go", PkgName: "pkg", Meta: map[string]any{basetypes.MetaParameterKind: "original"}},
				{ID: "b", Name: "beta", Kind: basetypes.KindFunction, Language: "go", FilePath: "b.go", PkgName: "pkg"},
				{ID: "c", Name: "other", Kind: basetypes.KindLocal, Language: "java", FilePath: "c.java", PkgName: "other"},
			}
			applyQuerySQLiteScope(t, nodes, nil)
			firstID, secondID, thirdID := nodes[0].ID, nodes[1].ID, nodes[2].ID
			for _, node := range nodes {
				if err := store.AddNodeContext(t.Context(), node); err != nil {
					t.Fatal(err)
				}
			}
			for _, line := range []int{1, 2} {
				if err := store.AddEdgeContext(t.Context(), &basetypes.Edge{From: firstID, To: secondID, Kind: basetypes.EdgeCalls, SourceFile: "a.go", Line: line}); err != nil {
					t.Fatal(err)
				}
			}
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			request := toolscontract.NodeCatalogRequest{Kinds: []basetypes.NodeKind{basetypes.KindFunction}, Languages: []string{"go"}, CatalogScope: toolscontract.CatalogScope{Packages: []string{"pkg"}}, CatalogPage: toolscontract.CatalogPage{Limit: 1}}
			first, err := service.QueryNodes(t.Context(), request)
			if err != nil || len(first.Nodes) != 1 || first.Nodes[0].ID != firstID || !first.Truncated || first.NextOffset != 1 {
				t.Fatalf("first page=%+v error=%v", first, err)
			}
			first.Nodes[0].Meta[basetypes.MetaParameterKind] = "changed"
			identityRequest := request
			identityRequest.IdentityOnly = true
			identityPage, err := service.QueryNodes(t.Context(), identityRequest)
			if err != nil || identityPage.SnapshotIdentity != first.SnapshotIdentity ||
				identityPage.NextOffset != first.NextOffset || !identityPage.Truncated ||
				!reflect.DeepEqual(catalogNodeIDs(identityPage.Nodes), []string{firstID}) || identityPage.Nodes[0].Meta != nil {
				t.Fatalf("identity page=%+v error=%v", identityPage, err)
			}
			batch, err := service.GetNodes(t.Context(), toolscontract.NodeBatchRequest{IDs: []string{secondID, firstID, "missing", secondID, ""}, ExpectedSnapshotIdentity: first.SnapshotIdentity})
			if err != nil || !reflect.DeepEqual(catalogNodeIDs(batch.Nodes), []string{secondID, firstID}) || !reflect.DeepEqual(batch.MissingIDs, []string{"missing"}) || batch.Nodes[1].Meta[basetypes.MetaParameterKind] != "original" {
				t.Fatalf("batch=%+v error=%v", batch, err)
			}
			request.Offset, request.ExpectedSnapshotIdentity = first.NextOffset, first.SnapshotIdentity
			second, err := service.QueryNodes(t.Context(), request)
			if err != nil || !reflect.DeepEqual(catalogNodeIDs(second.Nodes), []string{secondID}) || second.Truncated || second.NextOffset != 0 {
				t.Fatalf("second page=%+v error=%v", second, err)
			}
			filtered, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{FilePaths: []string{"c.java"}, UnitIDs: nil})
			if err != nil || !reflect.DeepEqual(catalogNodeIDs(filtered.Nodes), []string{thirdID}) {
				t.Fatalf("file filter=%+v error=%v", filtered, err)
			}
			edgeRequest := toolscontract.EdgeCatalogRequest{Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, FromIDs: []string{firstID}, ToIDs: []string{secondID}, CatalogPage: toolscontract.CatalogPage{Limit: 1}}
			edgePage, err := service.QueryEdges(t.Context(), edgeRequest)
			if err != nil || len(edgePage.Edges) != 1 || edgePage.Edges[0].Line != 1 || !edgePage.Truncated {
				t.Fatalf("edge page=%+v error=%v", edgePage, err)
			}
			edgeRequest.Offset, edgeRequest.ExpectedSnapshotIdentity = edgePage.NextOffset, edgePage.SnapshotIdentity
			edgePage, err = service.QueryEdges(t.Context(), edgeRequest)
			if err != nil || len(edgePage.Edges) != 1 || edgePage.Edges[0].Line != 2 || edgePage.Truncated {
				t.Fatalf("edge continuation=%+v error=%v", edgePage, err)
			}
			missing, err := service.GetNodes(t.Context(), toolscontract.NodeBatchRequest{IDs: []string{firstID, thirdID}, Scope: toolscontract.ScopeFilter{Language: "java"}})
			if err != nil || !reflect.DeepEqual(catalogNodeIDs(missing.Nodes), []string{thirdID}) || !reflect.DeepEqual(missing.MissingIDs, []string{firstID}) {
				t.Fatalf("scoped batch=%+v error=%v", missing, err)
			}
		})
	}
}

type unsupportedCatalogReader struct{ graph_store.ContextReader }

// TestCatalogFailuresNeverBecomeEmptyResults checks cancellation, stale pages and unsupported capabilities.
func TestCatalogFailuresNeverBecomeEmptyResults(t *testing.T) {
	service, err := NewService(graph_memory.New())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name     string
		ctx      context.Context
		expected string
		want     error
	}{
		{"canceled", canceled, "", context.Canceled},
		{"stale", t.Context(), "stale", toolscontract.ErrRevisionMismatch},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, nodeErr := service.QueryNodes(test.ctx, toolscontract.NodeCatalogRequest{CatalogPage: toolscontract.CatalogPage{ExpectedSnapshotIdentity: test.expected}})
			_, edgeErr := service.QueryEdges(test.ctx, toolscontract.EdgeCatalogRequest{CatalogPage: toolscontract.CatalogPage{ExpectedSnapshotIdentity: test.expected}})
			_, batchErr := service.GetNodes(test.ctx, toolscontract.NodeBatchRequest{IDs: []string{"x"}, ExpectedSnapshotIdentity: test.expected})
			for _, err := range []error{nodeErr, edgeErr, batchErr} {
				if !errors.Is(err, test.want) {
					t.Fatalf("error=%v, want %v", err, test.want)
				}
			}
		})
	}
	_, nodeErr := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{Kinds: []basetypes.NodeKind{"unknown"}})
	_, edgeErr := service.QueryEdges(t.Context(), toolscontract.EdgeCatalogRequest{Kinds: []basetypes.EdgeKind{"unknown"}})
	for _, err := range []error{nodeErr, edgeErr} {
		if !errors.Is(err, toolscontract.ErrInvalidCatalogQuery) || toolscontract.ErrorCode(err) != toolscontract.ErrorCodeInvalidCatalogQuery {
			t.Fatalf("kind validation=%v", err)
		}
	}
	service.store = unsupportedCatalogReader{ContextReader: service.store}
	_, nodeErr = service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{})
	_, edgeErr = service.QueryEdges(t.Context(), toolscontract.EdgeCatalogRequest{})
	for _, err := range []error{nodeErr, edgeErr} {
		if !errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
			t.Fatalf("unsupported=%v", err)
		}
	}
	if got := normalizedCatalogPage(toolscontract.CatalogPage{Limit: toolscontract.MaxCatalogLimit + 1, Offset: -1}); got.Limit != toolscontract.MaxCatalogLimit || got.Offset != 0 {
		t.Fatalf("page budget=%+v", got)
	}
}

// catalogNodeIDs returns exact ordered identities for assertions.
func catalogNodeIDs(nodes []toolscontract.NodeInfo) []string {
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, node.ID)
	}
	return result
}
