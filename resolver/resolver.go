// Package resolver resolves UNRS graph edges to concrete nodes.
// Self-contained — no dependency on resolver2.
package resolver

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
)

// WorkspaceMembership maps a repo prefix to its workspace ID.
// Used by cross-repo resolution to determine workspace boundaries.
type WorkspaceMembership func(repoPrefix string) string

type Resolver struct {
	graph               graph_store.ContextGraphWriter
	workspaceMembership WorkspaceMembership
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

// ResolveAll resolves UNRS semantic edges in the graph.
func (r *Resolver) ResolveAll(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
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

// InferOverrides detects method overrides from parent types.
func (r *Resolver) InferOverrides(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.InferOverrides(ctx, r.graph)
}

// SetLSPHelper injects compiler-grade symbol resolution (noop in resolver).
func (r *Resolver) SetLSPHelper(h interface{}) { /* noop */ }

// ResolveSpeculativeDispatch creates speculative dispatch edges for blind-spot call shapes.
func (r *Resolver) ResolveSpeculativeDispatch(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.ResolveSpeculativeDispatch(ctx, r.graph)
}

// SynthesizeExternalCalls creates placeholder nodes for external calls.
func (r *Resolver) SynthesizeExternalCalls(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	return passes.SynthesizeExternalCalls(ctx, r.graph)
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
