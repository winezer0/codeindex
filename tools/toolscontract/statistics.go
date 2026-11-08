package toolscontract

import (
	"context"
	"sort"
	"time"

	"github.com/winezer0/parser/basetypes"
)

// MaxStatisticsWorkLimit bounds supplemental scans and leaves room for the overflow sentinel.
const MaxStatisticsWorkLimit = 1000000

// StatsQuery selects persisted graph statistics under the active snapshot lease.
type StatsQuery struct {
	WorkspaceID              string   `json:"workspace_id,omitempty"`
	RepoPrefix               string   `json:"repo_prefix,omitempty"`
	ProjectID                string   `json:"project_id,omitempty"`
	ScopeID                  string   `json:"scope_id,omitempty"`
	Packages                 []string `json:"packages,omitempty"`
	ExpectedSnapshotIdentity string   `json:"expected_snapshot_identity,omitempty"`
	MaxNodes                 int      `json:"max_nodes,omitempty"`
	MaxEdges                 int      `json:"max_edges,omitempty"`
}

// QueryTruncation describes bounded query work without implying completeness.
type QueryTruncation struct {
	Truncated    bool     `json:"truncated"`
	Reasons      []string `json:"reasons,omitempty"`
	ScannedNodes int      `json:"scanned_nodes,omitempty"`
	ScannedEdges int      `json:"scanned_edges,omitempty"`
	Depth        int      `json:"depth,omitempty"`
}

// GraphStats contains exact persisted aggregate counts and explicitly bounded quality evidence.
// Overlay facts do not change indexed counts; SnapshotIdentity identifies the active leased view.
type GraphStats struct {
	SnapshotIdentity                  string          `json:"snapshot_identity"`
	IndexedAt                         *time.Time      `json:"indexed_at,omitempty"`
	TotalNodes                        int             `json:"total_nodes"`
	TotalEdges                        int             `json:"total_edges"`
	FileCount                         int             `json:"file_count,omitempty"`
	PackageCount                      int             `json:"package_count,omitempty"`
	InternalPackageCount              int             `json:"internal_package_count,omitempty"`
	StdlibCallPackageCount            int             `json:"stdlib_call_package_count,omitempty"`
	DependencyCallPackageCount        int             `json:"dependency_call_package_count,omitempty"`
	PackageStatsExact                 bool            `json:"package_stats_exact"`
	EntrypointCount                   int             `json:"entrypoint_count"`
	EntrypointCountExact              bool            `json:"entrypoint_count_exact"`
	ObservedNodeKindCount             int             `json:"observed_node_kind_count,omitempty"`
	UnknownNodeKinds                  []string        `json:"unknown_node_kinds,omitempty"`
	NodeKinds                         map[string]int  `json:"node_kinds"`
	Languages                         map[string]int  `json:"languages"`
	EdgeKinds                         map[string]int  `json:"edge_kinds,omitempty"`
	NodeResolutionStates              map[string]int  `json:"node_resolution_states,omitempty"`
	EdgeResolutionStates              map[string]int  `json:"edge_resolution_states,omitempty"`
	EdgeOrigins                       map[string]int  `json:"edge_origins,omitempty"`
	EdgeResolutionSources             map[string]int  `json:"edge_resolution_sources,omitempty"`
	TopPackages                       map[string]int  `json:"top_packages,omitempty"`
	TopFiles                          map[string]int  `json:"top_files,omitempty"`
	TopPackageEdges                   map[string]int  `json:"top_package_edges,omitempty"`
	UnresolvedEdgeKinds               map[string]int  `json:"unresolved_edge_kinds,omitempty"`
	TopUnresolvedPackages             map[string]int  `json:"top_unresolved_packages,omitempty"`
	TopUnresolvedFiles                map[string]int  `json:"top_unresolved_files,omitempty"`
	TopEntrypointPackages             map[string]int  `json:"top_entrypoint_packages,omitempty"`
	TopEntrypointFiles                map[string]int  `json:"top_entrypoint_files,omitempty"`
	SourceNodeCount                   int             `json:"source_node_count,omitempty"`
	SinkNodeCount                     int             `json:"sink_node_count,omitempty"`
	IsolatedNodeCount                 int             `json:"isolated_node_count,omitempty"`
	ResolvedEdgeCount                 int             `json:"resolved_edge_count,omitempty"`
	UnresolvedEdgeCount               int             `json:"unresolved_edge_count,omitempty"`
	CandidateEvidenceEdgeCount        int             `json:"candidate_evidence_edge_count,omitempty"`
	ResolvedCandidateEvidenceCount    int             `json:"resolved_candidate_evidence_count,omitempty"`
	SelectionCandidateResidueCount    int             `json:"selection_candidate_residue_count,omitempty"`
	AuditCandidateEvidenceCount       int             `json:"audit_candidate_evidence_count,omitempty"`
	SpeculativeResolvedEdgeCount      int             `json:"speculative_resolved_edge_count,omitempty"`
	UNRSTargetNodeCount               int             `json:"unrs_target_node_count,omitempty"`
	CallEdgeTotal                     int             `json:"call_edge_total,omitempty"`
	ResolvedCallEdgeCount             int             `json:"resolved_call_edge_count,omitempty"`
	UnresolvedCallEdgeCount           int             `json:"unresolved_call_edge_count,omitempty"`
	ExactCatalogResolvedEdgeCount     int             `json:"exact_catalog_resolved_edge_count,omitempty"`
	CallableFallbackResolvedEdgeCount int             `json:"callable_fallback_resolved_edge_count,omitempty"`
	EdgeQualityExact                  bool            `json:"edge_quality_exact"`
	SupplementTruncation              QueryTruncation `json:"supplement_truncation"`
}

// SetNodeKindMetadata derives deterministic observed and unknown kind summaries.
func (s *GraphStats) SetNodeKindMetadata() {
	if s == nil {
		return
	}
	if s.NodeKinds == nil {
		s.NodeKinds = map[string]int{}
	}
	if s.Languages == nil {
		s.Languages = map[string]int{}
	}
	s.ObservedNodeKindCount = len(s.NodeKinds)
	s.UnknownNodeKinds = make([]string, 0, len(s.NodeKinds))
	for kind := range s.NodeKinds {
		if !basetypes.ValidNodeKind(basetypes.NodeKind(kind)) {
			s.UnknownNodeKinds = append(s.UnknownNodeKinds, kind)
		}
	}
	sort.Strings(s.UnknownNodeKinds)
}

// StatisticsService exposes graph health without exposing the storage backend.
type StatisticsService interface {
	QueryStatistics(context.Context, StatsQuery) (GraphStats, error)
}
