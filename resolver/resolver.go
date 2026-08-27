// Package resolver resolves UNRS graph edges to concrete nodes.
// Self-contained — no dependency on resolver2.
package resolver

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

// WorkspaceMembership maps a repo prefix to its workspace ID.
// Used by cross-repo resolution to determine workspace boundaries.
type WorkspaceMembership func(repoPrefix string) string

type Resolver struct {
	graph               graph_store.ContextGraphWriter
	workspaceMembership WorkspaceMembership
	callFilter          *callfilter.Filter
	callFilterErr       error
	filterStats         callfilter.Stats
	resolutionMetrics   ResolutionMetrics
}

// ResolutionMetrics summarizes the bounded cost and outcomes of the latest ResolveAll run.
type ResolutionMetrics struct {
	Edges                     int            `json:"edges"`
	Resolved                  int            `json:"resolved"`
	Ambiguous                 int            `json:"ambiguous"`
	Unresolved                int            `json:"unresolved"`
	Missing                   int            `json:"missing"`
	External                  int            `json:"external"`
	CandidateEdges            int            `json:"candidate_edges"`
	CandidateCount            int            `json:"candidate_count"`
	MaxCandidates             int            `json:"max_candidates"`
	CandidateMetadataBytes    int            `json:"candidate_metadata_bytes"`
	MaxCandidateMetadataBytes int            `json:"max_candidate_metadata_bytes"`
	CandidateSources          map[string]int `json:"candidate_sources,omitempty"`
	ReceiverEvidenceEdges     int            `json:"receiver_evidence_edges"`
	ImportEvidenceEdges       int            `json:"import_evidence_edges"`
	WorkspaceEvidenceEdges    int            `json:"workspace_evidence_edges"`
	DynamicEdges              int            `json:"dynamic_edges"`
	DynamicCandidateEdges     int            `json:"dynamic_candidate_edges"`
	DynamicTruncatedEdges     int            `json:"dynamic_truncated_edges"`
	CrossRepoCandidateEdges   int            `json:"cross_repo_candidate_edges"`
	Duration                  time.Duration  `json:"duration"`
}

func New(g graph_store.ContextGraphWriter) *Resolver {
	return &Resolver{graph: g}
}

func (r *Resolver) SetGraph(g graph_store.ContextGraphWriter) {
	if g == nil {
		return
	}
	r.graph = g
}

// SetWorkspaceMembership installs the workspace lookup callback for cross-repo resolution.
func (r *Resolver) SetWorkspaceMembership(fn WorkspaceMembership) {
	r.workspaceMembership = fn
}

func (r *Resolver) Graph() graph_store.ContextGraphWriter { return r.graph }

// SetCallFilter installs the exact-match low-value call filter used by resolver passes.
func (r *Resolver) SetCallFilter(filter *callfilter.Filter) {
	if r == nil {
		return
	}
	r.callFilter = filter
	r.callFilterErr = nil
}

func (r *Resolver) ensureCallFilter() (*callfilter.Filter, error) {
	if r.callFilter != nil || r.callFilterErr != nil {
		return r.callFilter, r.callFilterErr
	}
	r.callFilter, r.callFilterErr = callfilter.LoadEmbedded()
	return r.callFilter, r.callFilterErr
}

// TakeCallFilterStats returns and clears resolver-side filtering statistics.
func (r *Resolver) TakeCallFilterStats() callfilter.Stats {
	if r == nil {
		return callfilter.Stats{}
	}
	stats := r.filterStats.Clone()
	r.filterStats = callfilter.Stats{}
	return stats
}

// TakeResolutionMetrics returns and clears metrics from the latest ResolveAll run.
func (r *Resolver) TakeResolutionMetrics() ResolutionMetrics {
	if r == nil {
		return ResolutionMetrics{}
	}
	metrics := r.resolutionMetrics
	r.resolutionMetrics = ResolutionMetrics{}
	return metrics
}

// SummarizeResolutionMetrics summarizes call-edge outcomes without reading a graph backend.
func SummarizeResolutionMetrics(edges []*basetypes.Edge, duration time.Duration) ResolutionMetrics {
	metrics := ResolutionMetrics{Duration: duration, CandidateSources: make(map[string]int)}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		metrics.Edges++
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
		if edge.ResolutionEvidence&basetypes.EvidenceReceiverType != 0 {
			metrics.ReceiverEvidenceEdges++
		}
		if edge.ResolutionEvidence&(basetypes.EvidenceExplicitImport|basetypes.EvidenceModuleBinding) != 0 {
			metrics.ImportEvidenceEdges++
		}
		if edge.ResolutionEvidence&basetypes.EvidenceWorkspaceIndex != 0 {
			metrics.WorkspaceEvidenceEdges++
		}
		if basetypes.IsDynamicCallEdge(edge) {
			metrics.DynamicEdges++
		}
		ids, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
		if len(ids) == 0 {
			if basetypes.IsDynamicCallEdge(edge) && candidateCount(edge) > 0 {
				metrics.DynamicTruncatedEdges++
			}
			continue
		}
		metrics.CandidateEdges++
		metrics.CandidateCount += len(ids)
		if len(ids) > metrics.MaxCandidates {
			metrics.MaxCandidates = len(ids)
		}
		metadataBytes := candidateMetadataSize(edge)
		metrics.CandidateMetadataBytes += metadataBytes
		if metadataBytes > metrics.MaxCandidateMetadataBytes {
			metrics.MaxCandidateMetadataBytes = metadataBytes
		}
		source, _ := edge.Meta[basetypes.MetaCandidateSource].(string)
		if source == "" {
			source = "unspecified"
		}
		metrics.CandidateSources[source]++
		if basetypes.IsDynamicCallEdge(edge) {
			metrics.DynamicCandidateEdges++
		}
		if strings.HasPrefix(source, "crossrepo_") {
			metrics.CrossRepoCandidateEdges++
		}
	}
	return metrics
}

func candidateCount(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	switch value := edge.Meta[basetypes.MetaCandidateCount].(type) {
	case int:
		return value
	case float64:
		return int(value)
	default:
		return 0
	}
}

// MeasureResolutionMetrics summarizes the final persisted call-edge state.
func MeasureResolutionMetrics(ctx context.Context, graph graph_store.ContextReader, duration time.Duration) (ResolutionMetrics, error) {
	edges, err := graph_store.ReadAllEdgesStrict(ctx, graph)
	if err != nil {
		return ResolutionMetrics{}, err
	}
	return SummarizeResolutionMetrics(edges, duration), nil
}

func candidateMetadataSize(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	value := map[string]any{
		basetypes.MetaCandidateCount:    edge.Meta[basetypes.MetaCandidateCount],
		basetypes.MetaCandidateIDs:      edge.Meta[basetypes.MetaCandidateIDs],
		basetypes.MetaCandidateSource:   edge.Meta[basetypes.MetaCandidateSource],
		basetypes.MetaCandidateEvidence: edge.Meta[basetypes.MetaCandidateEvidence],
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	return len(encoded)
}

// ResolveAll resolves UNRS semantic edges in the graph.
func (r *Resolver) ResolveAll(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	if _, err := r.ensureCallFilter(); err != nil {
		return 0, err
	}
	return r.resolveAll(ctx)
}

// InferImplements detects interface implementations from method sets.
func (r *Resolver) InferImplements(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.InferImplements(ctx, r.graph)
}

// SetLSPHelper injects compiler-grade symbol resolution (noop in resolver).
func (r *Resolver) SetLSPHelper(h interface{}) { /* noop */ }

// ResolveDynamicDispatch annotates dynamic call edges with candidate evidence.
func (r *Resolver) ResolveDynamicDispatch(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.ResolveSpeculativeDispatch(ctx, r.graph)
}

// ResolveSpeculativeDispatch preserves the existing resolver entry point while
// delegating to the candidate-evidence implementation.
func (r *Resolver) ResolveSpeculativeDispatch(ctx context.Context) (int, error) {
	return r.ResolveDynamicDispatch(ctx)
}

// SynthesizeExternalCalls creates placeholder nodes for external calls.
func (r *Resolver) SynthesizeExternalCalls(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	filter, err := r.ensureCallFilter()
	if err != nil {
		return 0, err
	}
	count, stats, err := passes.SynthesizeExternalCallsWithFilter(ctx, r.graph, filter)
	r.filterStats.Merge(stats)
	return count, err
}

// NormalizeExternalCallProvenance upgrades structured external call metadata.
func (r *Resolver) NormalizeExternalCallProvenance(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.NormalizeExternalCallProvenance(ctx, r.graph)
}

// BindBareNames resolves bare identifier references to their definitions.
func (r *Resolver) BindBareNames(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.BindBareNameScopeRefs(ctx, r.graph)
}

// RebindReceivers re-resolves method calls after receiver types are inferred.
func (r *Resolver) RebindReceivers(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.ResolveMethodCallRebind(ctx, r.graph)
}
