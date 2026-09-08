// Package resolver exposes the stable call-target resolution API.
package resolver

import (
	"context"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/calltarget"
	resolverconcurrency "github.com/winezer0/codeindex/resolver/concurrency"
	"github.com/winezer0/codeindex/resolver/quality"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/parser/basetypes"
)

type (
	Resolver                = calltarget.Resolver
	ResolverContext         = calltarget.ResolverContext
	RunResult               = calltarget.RunResult
	ResolutionMetrics       = resolutionmetrics.Metrics
	WorkspaceMembership     = calltarget.WorkspaceMembership
	DynamicDispatchResolver = calltarget.DynamicDispatchResolver
	ResolutionReport        = quality.ResolutionReport
	QualityThresholds       = quality.QualityThresholds
	ConcurrencyAnnotation   = resolverconcurrency.ConcurrencyAnnotation
)

// New creates a resolver for the supplied graph.
func New(graph graph_store.ContextGraphWriter) *Resolver {
	return calltarget.New(graph)
}

// FilterCallCandidatesByArity removes callable candidates incompatible with the call arity.
func FilterCallCandidatesByArity(edge *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	return calltarget.FilterCallCandidatesByArity(edge, candidates)
}

// SummarizeResolutionMetrics summarizes already-loaded graph edges.
func SummarizeResolutionMetrics(edges []*basetypes.Edge, duration time.Duration) ResolutionMetrics {
	return resolutionmetrics.Summarize(edges, duration)
}

// MeasureResolutionMetrics reads and summarizes the final graph state.
func MeasureResolutionMetrics(ctx context.Context, graph graph_store.ContextReader, duration time.Duration) (ResolutionMetrics, error) {
	return resolutionmetrics.Measure(ctx, graph, duration)
}

// BuildResolutionReport reads the graph and produces a quality report.
func BuildResolutionReport(ctx context.Context, graph graph_store.ContextReader) (ResolutionReport, error) {
	return quality.BuildResolutionReport(ctx, graph)
}

// ClassifyConcurrency classifies concurrency behavior for one node.
func ClassifyConcurrency(ctx context.Context, graph graph_store.ContextReader, nodeID string) (ConcurrencyAnnotation, error) {
	return resolverconcurrency.ClassifyConcurrency(ctx, graph, nodeID)
}
