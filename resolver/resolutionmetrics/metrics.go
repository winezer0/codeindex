// Package resolutionmetrics reports resolver outcomes from persisted call edges.
package resolutionmetrics

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// Metrics summarizes the bounded cost and outcomes of one resolution run.
type Metrics struct {
	Edges                                 int            `json:"edges"`
	Resolved                              int            `json:"resolved"`
	Ambiguous                             int            `json:"ambiguous"`
	Unresolved                            int            `json:"unresolved"`
	Missing                               int            `json:"missing"`
	External                              int            `json:"external"`
	CandidateEdges                        int            `json:"candidate_edges"`
	CandidateCount                        int            `json:"candidate_count"`
	MaxCandidates                         int            `json:"max_candidates"`
	CandidateMetadataBytes                int            `json:"candidate_metadata_bytes"`
	MaxCandidateMetadataBytes             int            `json:"max_candidate_metadata_bytes"`
	CandidateSources                      map[string]int `json:"candidate_sources,omitempty"`
	CandidateConflictEdges                int            `json:"candidate_conflict_edges"`
	CandidateTruncatedEdges               int            `json:"candidate_truncated_edges"`
	ReceiverEvidenceEdges                 int            `json:"receiver_evidence_edges"`
	ImportEvidenceEdges                   int            `json:"import_evidence_edges"`
	WorkspaceEvidenceEdges                int            `json:"workspace_evidence_edges"`
	DynamicEdges                          int            `json:"dynamic_edges"`
	DynamicCandidateEdges                 int            `json:"dynamic_candidate_edges"`
	DynamicTruncatedEdges                 int            `json:"dynamic_truncated_edges"`
	CrossRepoCandidateEdges               int            `json:"cross_repo_candidate_edges"`
	CallablePolicyRejected                int            `json:"callable_policy_rejected"`
	CallablePolicyIndeterminate           int            `json:"callable_policy_indeterminate"`
	CallablePolicyRejectedCandidates      int            `json:"callable_policy_rejected_candidates"`
	CallablePolicyIndeterminateCandidates int            `json:"callable_policy_indeterminate_candidates"`
	CallablePolicyReasons                 map[string]int `json:"callable_policy_reasons,omitempty"`
	ResolutionDuration                    time.Duration  `json:"resolution_duration"`
}

// Summarize reports call-edge outcomes without reading a graph backend.
func Summarize(edges []*basetypes.Edge, duration time.Duration) Metrics {
	metrics := Metrics{ResolutionDuration: duration, CandidateSources: make(map[string]int), CallablePolicyReasons: make(map[string]int)}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		metrics.Edges++
		classifyResolutionState(&metrics, edge)
		classifyEvidence(&metrics, edge)
		classifyCandidates(&metrics, edge)
	}
	return metrics
}

// Measure reads persisted edges and summarizes their final state.
func Measure(ctx context.Context, graph graph_store.ContextReader, duration time.Duration) (Metrics, error) {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return Metrics{}, err
	}
	return Summarize(edges, duration), nil
}

// classifyResolutionState counts the structured resolution state.
func classifyResolutionState(metrics *Metrics, edge *basetypes.Edge) {
	switch edge.ResolutionState {
	case basetypes.ResolutionResolved:
		metrics.Resolved++
	case basetypes.ResolutionAmbiguous:
		metrics.Ambiguous++
	case basetypes.ResolutionUnresolved:
		metrics.Unresolved++
	case basetypes.ResolutionMissing:
		metrics.Missing++
	case basetypes.ResolutionExternal:
		metrics.External++
	}
}

// classifyEvidence counts structural and callable-policy evidence.
func classifyEvidence(metrics *Metrics, edge *basetypes.Edge) {
	if edge.ResolutionEvidence&basetypes.EvidenceReceiverType != 0 {
		metrics.ReceiverEvidenceEdges++
	}
	if edge.ResolutionEvidence&(basetypes.EvidenceExplicitImport|basetypes.EvidenceModuleBinding) != 0 {
		metrics.ImportEvidenceEdges++
	}
	if edge.ResolutionEvidence&basetypes.EvidenceWorkspaceIndex != 0 {
		metrics.WorkspaceEvidenceEdges++
	}
	if dynamicdispatch.IsEdge(edge) {
		metrics.DynamicEdges++
	}
	rejectedReasons := policyReasons(edge.Meta, basetypes.MetaCallablePolicyRejectedReasons)
	if len(rejectedReasons) > 0 {
		metrics.CallablePolicyRejected++
		metrics.CallablePolicyRejectedCandidates += policyCount(edge.Meta, basetypes.MetaCallablePolicyRejectedCount)
		for _, reason := range rejectedReasons {
			metrics.CallablePolicyReasons[reason]++
		}
	}
	indeterminateReasons := policyReasons(edge.Meta, basetypes.MetaCallablePolicyIndeterminateReasons)
	if len(indeterminateReasons) > 0 {
		metrics.CallablePolicyIndeterminate++
		metrics.CallablePolicyIndeterminateCandidates += policyCount(edge.Meta, basetypes.MetaCallablePolicyIndeterminateCount)
		for _, reason := range indeterminateReasons {
			metrics.CallablePolicyReasons[reason]++
		}
	}
}

// policyCount returns the persisted candidate count from the current protocol.
func policyCount(meta map[string]any, key string) int {
	return callablepolicy.MetadataCount(meta[key])
}

// policyReasons returns typed policy reasons from memory or JSON-shaped metadata.
func policyReasons(meta map[string]any, key string) []string {
	switch values := meta[key].(type) {
	case []string:
		return values
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if reason, ok := value.(string); ok {
				result = append(result, reason)
			}
		}
		return result
	default:
		return nil
	}
}

// classifyCandidates counts bounded candidate metadata and source categories.
func classifyCandidates(metrics *Metrics, edge *basetypes.Edge) {
	status, _ := edge.Meta[basetypes.MetaCandidateStatus].(string)
	if status == basetypes.CandidateStatusConflict {
		metrics.CandidateConflictEdges++
	}
	if status == basetypes.CandidateStatusTruncated {
		metrics.CandidateTruncatedEdges++
	}
	evidence, _ := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	ids := make([]string, 0, len(evidence))
	for _, candidate := range evidence {
		ids = append(ids, candidate.CandidateID)
	}
	if len(ids) == 0 {
		if dynamicdispatch.IsEdge(edge) && status == basetypes.CandidateStatusTruncated {
			metrics.DynamicTruncatedEdges++
		}
		return
	}
	metrics.CandidateEdges++
	metrics.CandidateCount += len(ids)
	if len(ids) > metrics.MaxCandidates {
		metrics.MaxCandidates = len(ids)
	}
	size := candidateMetadataSize(edge)
	metrics.CandidateMetadataBytes += size
	if size > metrics.MaxCandidateMetadataBytes {
		metrics.MaxCandidateMetadataBytes = size
	}
	source, _ := edge.Meta[basetypes.MetaCandidateSource].(string)
	if source == "" {
		source = "unspecified"
	}
	metrics.CandidateSources[source]++
	if dynamicdispatch.IsEdge(edge) {
		metrics.DynamicCandidateEdges++
	}
	if strings.HasPrefix(source, "crossrepo_") {
		metrics.CrossRepoCandidateEdges++
	}
}

// candidateMetadataSize returns the encoded size of bounded candidate fields.
func candidateMetadataSize(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	value := make(map[string]any)
	for _, key := range []string{basetypes.MetaCandidateCount, basetypes.MetaCandidateTotal, basetypes.MetaCandidateLimit,
		basetypes.MetaCandidateTruncated, basetypes.MetaCandidateSource,
		basetypes.MetaCandidateEvidence, basetypes.MetaCandidateStatus,
		basetypes.MetaCallablePolicyRejectedReasons, basetypes.MetaCallablePolicyIndeterminateReasons,
		basetypes.MetaCallablePolicyRejectedCount, basetypes.MetaCallablePolicyIndeterminateCount} {
		value[key] = edge.Meta[key]
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return len(encoded)
}
