package graphhttp

import (
	"net/http"
	"time"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

type scopedStatsResponse struct {
	SnapshotIdentity                  string                        `json:"snapshot_identity"`
	IndexedAt                         *time.Time                    `json:"indexed_at,omitempty"`
	TotalNodes                        int                           `json:"total_nodes"`
	TotalEdges                        int                           `json:"total_edges"`
	NodeKinds                         map[string]int                `json:"node_kinds"`
	Languages                         map[string]int                `json:"languages"`
	FileCount                         int                           `json:"file_count"`
	PackageCount                      int                           `json:"package_count"`
	InternalPackageCount              int                           `json:"internal_package_count"`
	StdlibCallPackageCount            int                           `json:"stdlib_call_package_count"`
	DependencyCallPackageCount        int                           `json:"dependency_call_package_count"`
	PackageStatsExact                 bool                          `json:"package_stats_exact"`
	EntrypointCount                   int                           `json:"entrypoint_count"`
	EntrypointCountExact              bool                          `json:"entrypoint_count_exact"`
	SourceSize                        int64                         `json:"source_size"`
	ObservedNodeKindCount             int                           `json:"observed_node_kind_count"`
	UnknownNodeKinds                  []string                      `json:"unknown_node_kinds"`
	EdgeKinds                         map[string]int                `json:"edge_kinds"`
	NodeResolutionStates              map[string]int                `json:"node_resolution_states"`
	EdgeResolutionStates              map[string]int                `json:"edge_resolution_states"`
	EdgeOrigins                       map[string]int                `json:"edge_origins"`
	EdgeResolutionSources             map[string]int                `json:"edge_resolution_sources"`
	TopPackages                       map[string]int                `json:"top_packages"`
	TopFiles                          map[string]int                `json:"top_files"`
	TopPackageEdges                   map[string]int                `json:"top_package_edges"`
	UnresolvedEdgeKinds               map[string]int                `json:"unresolved_edge_kinds"`
	TopUnresolvedPackages             map[string]int                `json:"top_unresolved_packages"`
	TopUnresolvedFiles                map[string]int                `json:"top_unresolved_files"`
	TopEntrypointPackages             map[string]int                `json:"top_entrypoint_packages"`
	TopEntrypointFiles                map[string]int                `json:"top_entrypoint_files"`
	SourceNodeCount                   int                           `json:"source_node_count"`
	SinkNodeCount                     int                           `json:"sink_node_count"`
	IsolatedNodeCount                 int                           `json:"isolated_node_count"`
	ResolvedEdgeCount                 int                           `json:"resolved_edge_count"`
	UnresolvedEdgeCount               int                           `json:"unresolved_edge_count"`
	CandidateEvidenceEdgeCount        int                           `json:"candidate_evidence_edge_count"`
	ResolvedCandidateEvidenceCount    int                           `json:"resolved_candidate_evidence_count"`
	SelectionCandidateResidueCount    int                           `json:"selection_candidate_residue_count"`
	AuditCandidateEvidenceCount       int                           `json:"audit_candidate_evidence_count"`
	SpeculativeResolvedEdgeCount      int                           `json:"speculative_resolved_edge_count"`
	UNRSTargetNodeCount               int                           `json:"unrs_target_node_count"`
	CallEdgeTotal                     int                           `json:"call_edge_total"`
	ResolvedCallEdgeCount             int                           `json:"resolved_call_edge_count"`
	UnresolvedCallEdgeCount           int                           `json:"unresolved_call_edge_count"`
	ExactCatalogResolvedEdgeCount     int                           `json:"exact_catalog_resolved_edge_count"`
	CallableFallbackResolvedEdgeCount int                           `json:"callable_fallback_resolved_edge_count"`
	EdgeQualityExact                  bool                          `json:"edge_quality_exact"`
	SupplementTruncation              toolscontract.QueryTruncation `json:"supplement_truncation"`
}

// stats returns scope-aware node, edge, file, and source-size metrics.
func (s *handler) stats(w http.ResponseWriter, r *http.Request) {
	if !s.state.Metadata().Open {
		httpapi.WriteError(w, http.StatusConflict, httpapi.ErrProjectNotLoaded)
		return
	}
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	scope := httpapi.Scope(r)
	var stats toolscontract.GraphStats
	var files []FileSummary
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		stats, err = service.QueryStatistics(queryContext, toolscontract.StatsQuery{
			WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID,
			ScopeID: scope.ScopeID, Packages: httpapi.Split(r, "package"),
		})
		if err != nil {
			return err
		}
		fileNodes, _, err := collectCodeIndexNodes(queryContext, service, toolscontract.NodeCatalogRequest{
			CatalogScope: requestCatalogScope(r), CatalogPage: toolscontract.CatalogPage{ExpectedSnapshotIdentity: stats.SnapshotIdentity},
			Kinds: []basetypes.NodeKind{basetypes.KindFile},
		}, 0)
		if err != nil {
			return err
		}
		files = summarizeFiles(connection.Root, fileNodes, nil)
		return nil
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	result := scopedStatsResponse{
		SnapshotIdentity:                  stats.SnapshotIdentity,
		IndexedAt:                         stats.IndexedAt,
		TotalNodes:                        stats.TotalNodes,
		TotalEdges:                        stats.TotalEdges,
		FileCount:                         stats.FileCount,
		PackageCount:                      stats.PackageCount,
		InternalPackageCount:              stats.InternalPackageCount,
		StdlibCallPackageCount:            stats.StdlibCallPackageCount,
		DependencyCallPackageCount:        stats.DependencyCallPackageCount,
		PackageStatsExact:                 stats.PackageStatsExact,
		EntrypointCount:                   stats.EntrypointCount,
		EntrypointCountExact:              stats.EntrypointCountExact,
		NodeKinds:                         stats.NodeKinds,
		Languages:                         stats.Languages,
		EdgeKinds:                         stats.EdgeKinds,
		NodeResolutionStates:              stats.NodeResolutionStates,
		EdgeResolutionStates:              stats.EdgeResolutionStates,
		EdgeOrigins:                       stats.EdgeOrigins,
		EdgeResolutionSources:             stats.EdgeResolutionSources,
		TopPackages:                       stats.TopPackages,
		TopFiles:                          stats.TopFiles,
		TopPackageEdges:                   stats.TopPackageEdges,
		UnresolvedEdgeKinds:               stats.UnresolvedEdgeKinds,
		TopUnresolvedPackages:             stats.TopUnresolvedPackages,
		TopUnresolvedFiles:                stats.TopUnresolvedFiles,
		TopEntrypointPackages:             stats.TopEntrypointPackages,
		TopEntrypointFiles:                stats.TopEntrypointFiles,
		SourceNodeCount:                   stats.SourceNodeCount,
		SinkNodeCount:                     stats.SinkNodeCount,
		IsolatedNodeCount:                 stats.IsolatedNodeCount,
		ResolvedEdgeCount:                 stats.ResolvedEdgeCount,
		UnresolvedEdgeCount:               stats.UnresolvedEdgeCount,
		CandidateEvidenceEdgeCount:        stats.CandidateEvidenceEdgeCount,
		ResolvedCandidateEvidenceCount:    stats.ResolvedCandidateEvidenceCount,
		SelectionCandidateResidueCount:    stats.SelectionCandidateResidueCount,
		AuditCandidateEvidenceCount:       stats.AuditCandidateEvidenceCount,
		SpeculativeResolvedEdgeCount:      stats.SpeculativeResolvedEdgeCount,
		UNRSTargetNodeCount:               stats.UNRSTargetNodeCount,
		CallEdgeTotal:                     stats.CallEdgeTotal,
		ResolvedCallEdgeCount:             stats.ResolvedCallEdgeCount,
		UnresolvedCallEdgeCount:           stats.UnresolvedCallEdgeCount,
		ExactCatalogResolvedEdgeCount:     stats.ExactCatalogResolvedEdgeCount,
		CallableFallbackResolvedEdgeCount: stats.CallableFallbackResolvedEdgeCount,
		EdgeQualityExact:                  stats.EdgeQualityExact,
		SupplementTruncation:              stats.SupplementTruncation,
	}
	stats.SetNodeKindMetadata()
	result.ObservedNodeKindCount = stats.ObservedNodeKindCount
	result.UnknownNodeKinds = stats.UnknownNodeKinds
	for _, file := range files {
		result.SourceSize += file.Size
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}
