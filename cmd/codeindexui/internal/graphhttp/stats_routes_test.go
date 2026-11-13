package graphhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

type webStatisticsReader struct {
	*graph_memory.Graph
	counts      *toolscontract.GraphStats
	quality     *graph_store.EdgeQualityStats
	StatsQuery  graph_store.NodeQuery
	nodeQueries []graph_store.NodeQuery
}

// StatsQueryContext records native scope propagation and can supply isolated aggregate fixtures.
func (r *webStatisticsReader) StatsQueryContext(ctx context.Context, query graph_store.NodeQuery) (graph_store.GraphStats, error) {
	r.StatsQuery = query
	if r.counts != nil {
		return graph_store.GraphStats{TotalNodes: r.counts.TotalNodes, TotalEdges: r.counts.TotalEdges,
			ByKind: r.counts.NodeKinds, ByLanguage: r.counts.Languages}, nil
	}
	return r.Graph.StatsQueryContext(ctx, query)
}

// QueryNodesContext records the native page bounds instead of the removed provider calls.
func (r *webStatisticsReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	r.nodeQueries = append(r.nodeQueries, query)
	return r.Graph.QueryNodesContext(ctx, query)
}

// EdgeQualityStatsQueryContext supplies aggregate-only quality cases through the storage contract.
func (r *webStatisticsReader) EdgeQualityStatsQueryContext(ctx context.Context, query graph_store.EdgeQuery) (graph_store.EdgeQualityStats, error) {
	if r.quality != nil {
		return *r.quality, nil
	}
	return r.Graph.EdgeQualityStatsQueryContext(ctx, query)
}

// TestStatsReturnsExactEdgeQualityContract preserves every quality field through the shared public service.
func TestStatsReturnsExactEdgeQualityContract(t *testing.T) {
	counts := &toolscontract.GraphStats{
		PackageCount: 3, InternalPackageCount: 1, StdlibCallPackageCount: 1, DependencyCallPackageCount: 1, PackageStatsExact: true,
		TotalEdges:        14,
		ResolvedEdgeCount: 13, UnresolvedEdgeCount: 1,
		CandidateEvidenceEdgeCount: 1, UNRSTargetNodeCount: 1,
		ResolvedCandidateEvidenceCount: 2, SpeculativeResolvedEdgeCount: 3,
		SelectionCandidateResidueCount: 1, AuditCandidateEvidenceCount: 1,
		CallEdgeTotal: 4, ResolvedCallEdgeCount: 3, UnresolvedCallEdgeCount: 1,
		ExactCatalogResolvedEdgeCount: 8, CallableFallbackResolvedEdgeCount: 2,
		EdgeQualityExact: true,
	}
	reader := &webStatisticsReader{Graph: graph_memory.New(), counts: counts, quality: &graph_store.EdgeQualityStats{
		TotalEdgeCount: 14, ResolvedEdgeCount: 13, UnresolvedEdgeCount: 1,
		CandidateEvidenceEdgeCount: 1, VirtualUnresolvedTargetCount: 1,
		ResolvedCandidateEvidenceCount: 2, SpeculativeResolvedEdgeCount: 3,
		SelectionCandidateResidueCount: 1, AuditCandidateEvidenceCount: 1,
		CallEdgeCount: 4, ResolvedCallEdgeCount: 3, UnresolvedCallEdgeCount: 1,
		ExactCatalogResolvedCount: 8, CallableFallbackResolvedCount: 2,
	}}
	if err := reader.AddBatchContext(t.Context(), []*basetypes.Node{
		{ID: "local", Name: "caller", Kind: basetypes.KindFunction, PkgName: "app"},
		{ID: "stdlib", Name: "exec", Kind: basetypes.KindFunction, PkgName: "os/exec", ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal},
		{ID: "dependency", Name: "call", Kind: basetypes.KindFunction, PkgName: "example.com/lib", ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal},
	}, []*basetypes.Edge{
		{From: "local", To: "stdlib", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "local", To: "dependency", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}); err != nil {
		t.Fatal(err)
	}
	response := httpfixture.Serve(webCatalogHandler(t, reader), http.MethodGet, "/api/codegraph/stats", "")
	if response.Code != http.StatusOK {
		t.Fatalf("stats response = %d %s", response.Code, response.Body.String())
	}
	var body scopedStatsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.EdgeQualityExact || body.ResolvedEdgeCount+body.UnresolvedEdgeCount != body.TotalEdges {
		t.Fatalf("edge quality contract = %+v", body)
	}
	if body.CandidateEvidenceEdgeCount > body.UnresolvedEdgeCount || body.ResolvedCallEdgeCount+body.UnresolvedCallEdgeCount != body.CallEdgeTotal {
		t.Fatalf("edge quality subsets = %+v", body)
	}
	if body.ResolvedCandidateEvidenceCount != 2 || body.SpeculativeResolvedEdgeCount != 3 {
		t.Fatalf("resolved quality diagnostics = %+v", body)
	}
	if body.SelectionCandidateResidueCount != 1 || body.AuditCandidateEvidenceCount != 1 {
		t.Fatalf("candidate purpose diagnostics = %+v", body)
	}
	if body.ExactCatalogResolvedEdgeCount+body.CallableFallbackResolvedEdgeCount > body.ResolvedEdgeCount {
		t.Fatalf("resolved source partition = %+v", body)
	}
	if body.InternalPackageCount+body.StdlibCallPackageCount+body.DependencyCallPackageCount != body.PackageCount {
		t.Fatalf("package partition = %+v", body)
	}
}
