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
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/dataflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestLocalDataFlowPublicParity preserves outgoing canonical and compatibility facts on both backends.
func TestLocalDataFlowPublicParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "local.sqlite"))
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
			nodes := []*basetypes.Node{{ID: "a", Name: "a", Kind: basetypes.KindFunction, FilePath: "sample.go", PkgName: "source-package"},
				{ID: "b", Name: "b", Kind: basetypes.KindFunction, FilePath: "sample.go", PkgName: "target-package"}}
			edges := []*basetypes.Edge{
				{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved},
				{From: "a", To: "b", Kind: basetypes.EdgeReads, Origin: basetypes.OriginASTResolved},
				{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
				{From: "b", To: "a", Kind: basetypes.EdgeArgOf, Origin: basetypes.OriginASTResolved},
			}
			applyQuerySQLiteScope(t, nodes, edges)
			if err := store.AddBatchContext(t.Context(), nodes, edges); err != nil {
				t.Fatal(err)
			}
			revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
			if err != nil {
				t.Fatal(err)
			}
			facts := &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Edges: []*basetypes.Edge{
				{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeReturns, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaCallSiteID: "overlay"}},
			}}
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: facts})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			for _, limit := range []int{0, 1, 3} {
				result, err := service.QueryLocalDataFlow(t.Context(), toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID, MaxEdges: limit})
				if err != nil {
					t.Fatal(err)
				}
				native, err := dataflow.OutEdges(t.Context(), service.store, nodes[0].ID, querypolicy.Budget{MaxEdges: limit})
				if err != nil {
					t.Fatal(err)
				}
				want := make([]toolscontract.EdgeInfo, 0, len(native.Edges))
				for _, edge := range native.Edges {
					want = append(want, queryprojection.EdgeInfoFromEdge(edge))
				}
				if result.SnapshotIdentity == "" || !reflect.DeepEqual(result.Edges, want) || !reflect.DeepEqual(result.Truncation, queryprojection.TruncationFromNative(native.Truncation)) {
					t.Fatalf("result=%+v want edges=%+v truncation=%+v", result, want, native.Truncation)
				}
				if limit == 0 && len(result.Edges) != 3 || limit == 1 && !result.Truncation.Truncated {
					t.Fatalf("local direction or limit lost: %+v", result)
				}
			}
			result, err := service.QueryLocalDataFlow(t.Context(), toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID})
			if err != nil {
				t.Fatal(err)
			}
			for _, edge := range result.Edges {
				if edge.Kind == basetypes.EdgeReturns {
					edge.Meta[basetypes.MetaCallSiteID] = "mutated"
				}
			}
			if facts.Edges[0].Meta[basetypes.MetaCallSiteID] != "overlay" {
				t.Fatal("public data-flow evidence aliases overlay input")
			}
			outside, err := service.QueryLocalDataFlow(t.Context(), toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID,
				ExpectedSnapshotIdentity: result.SnapshotIdentity, Scope: toolscontract.ScopeFilter{Package: nodes[0].PkgName}})
			if err != nil || outside.SnapshotIdentity != result.SnapshotIdentity || outside.Truncation.Truncated || len(outside.Edges) != 0 {
				t.Fatalf("out-of-scope evidence=%+v error=%v", outside, err)
			}
			canceled, cancel := context.WithCancel(t.Context())
			cancel()
			for _, tc := range []struct {
				name    string
				ctx     context.Context
				request toolscontract.LocalDataFlowRequest
				want    error
			}{
				{"canceled", canceled, toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID}, context.Canceled},
				{"stale", t.Context(), toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID, ExpectedSnapshotIdentity: "stale"}, toolscontract.ErrRevisionMismatch},
				{"empty", t.Context(), toolscontract.LocalDataFlowRequest{}, toolscontract.ErrInvalidFlowQuery},
				{"negative", t.Context(), toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID, MaxEdges: -1}, toolscontract.ErrInvalidFlowQuery},
				{"missing", t.Context(), toolscontract.LocalDataFlowRequest{NodeID: "missing"}, toolscontract.ErrNodeNotFound},
				{"outside", t.Context(), toolscontract.LocalDataFlowRequest{NodeID: nodes[0].ID, Scope: toolscontract.ScopeFilter{WorkspaceID: "outside-workspace"}}, toolscontract.ErrNodeNotFound},
			} {
				t.Run(tc.name, func(t *testing.T) {
					got, err := service.QueryLocalDataFlow(tc.ctx, tc.request)
					if !errors.Is(err, tc.want) || !reflect.DeepEqual(got, toolscontract.LocalDataFlowResult{}) {
						t.Fatalf("result=%+v error=%v want=%v", got, err, tc.want)
					}
				})
			}
		})
	}
}
