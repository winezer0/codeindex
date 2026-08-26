// Package resolver resolves UNRS graph edges to concrete nodes.
// Self-contained — no dependency on resolver2.
package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/passes"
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
