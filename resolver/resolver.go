// Package resolver resolves UNRS graph edges to concrete nodes.
// Self-contained — no dependency on resolver2.
package resolver

import (
	"context"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
)

// WorkspaceMembership maps a repo prefix to its workspace ID.
// Used by cross-repo resolution to determine workspace boundaries.
type WorkspaceMembership func(repoPrefix string) string

type Resolver struct {
	graph               graph_store.Store
	mu                  *sync.Mutex
	workspaceMembership WorkspaceMembership
	context             context.Context
}

func New(g graph_store.Store) *Resolver {
	return &Resolver{graph: g, mu: g.ResolveMutex(), context: context.Background()}
}

// SetContext installs the cancellation context for the current resolver run.
func (r *Resolver) SetContext(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	r.context = ctx
}

func (r *Resolver) runContext() context.Context {
	if r == nil || r.context == nil {
		return context.Background()
	}
	return r.context
}

func (r *Resolver) SetGraph(g graph_store.Store) {
	if g == nil {
		return
	}
	if r.mu != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	r.graph = g
}

// SetWorkspaceMembership installs the workspace lookup callback for cross-repo resolution.
func (r *Resolver) SetWorkspaceMembership(fn WorkspaceMembership) {
	r.workspaceMembership = fn
}

func (r *Resolver) Graph() graph_store.Store { return r.graph }

// ResolveAll resolves UNRS semantic edges in the graph.
func (r *Resolver) ResolveAll() (int, error) {
	return r.ResolveAllWithContext()
}

// InferImplements detects interface implementations from method sets.
func (r *Resolver) InferImplements() (int, error) {
	return passes.InferImplements(r.runContext(), r.graph)
}

// InferOverrides detects method overrides from parent types.
func (r *Resolver) InferOverrides() (int, error) {
	return passes.InferOverrides(r.runContext(), r.graph)
}

// SetLSPHelper injects compiler-grade symbol resolution (noop in resolver).
func (r *Resolver) SetLSPHelper(h interface{}) { /* noop */ }

// ResolveSpeculativeDispatch creates speculative dispatch edges for blind-spot call shapes.
func (r *Resolver) ResolveSpeculativeDispatch() (int, error) {
	return passes.ResolveSpeculativeDispatch(r.runContext(), r.graph)
}

// SynthesizeExternalCalls creates placeholder nodes for external calls.
func (r *Resolver) SynthesizeExternalCalls() (int, error) {
	return passes.SynthesizeExternalCalls(r.runContext(), r.graph)
}

// NormalizeExternalCallProvenance upgrades structured external call metadata.
func (r *Resolver) NormalizeExternalCallProvenance() (int, error) {
	return passes.NormalizeExternalCallProvenance(r.runContext(), r.graph)
}

// BindBareNames resolves bare identifier references to their definitions.
func (r *Resolver) BindBareNames() (int, error) {
	return passes.BindBareNameScopeRefs(r.runContext(), r.graph)
}

// RebindReceivers re-resolves method calls after receiver types are inferred.
func (r *Resolver) RebindReceivers() (int, error) {
	return passes.ResolveMethodCallRebind(r.runContext(), r.graph)
}
