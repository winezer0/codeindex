// Package resolver3 resolves UNRS graph edges to concrete nodes.
// Self-contained — no dependency on resolver2.
package resolver3

import (
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver3/passes"
)

// WorkspaceMembership maps a repo prefix to its workspace ID.
// Used by cross-repo resolution to determine workspace boundaries.
type WorkspaceMembership func(repoPrefix string) string

type Resolver struct {
	graph               graph_store.Store
	mu                  *sync.Mutex
	workspaceMembership WorkspaceMembership
}

func New(g graph_store.Store) *Resolver {
	return &Resolver{graph: g, mu: g.ResolveMutex()}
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

// ResolveAll resolves all UNRS and import edges in the graph.
func (r *Resolver) ResolveAll() int {
	return r.ResolveAllWithContext()
}

// InferImplements detects interface implementations from method sets.
func (r *Resolver) InferImplements() int { return passes.InferImplements(r.graph) }

// InferOverrides detects method overrides from parent types.
func (r *Resolver) InferOverrides() int { return passes.InferOverrides(r.graph) }

// SetLSPHelper injects compiler-grade symbol resolution (noop in resolver3).
func (r *Resolver) SetLSPHelper(h interface{}) { /* noop */ }

// ResolveImports is handled inline in ResolveAll (UNRS::import::* pattern).
func (r *Resolver) ResolveImports() int { return 0 }

// SynthesizeFrameworks is handled by parser P2 processors in the new architecture.
func (r *Resolver) SynthesizeFrameworks() int { return 0 }

// ResolveCrossRepo is a separate concern (cross-repo edges are resolved by MultiIndexer).
func (r *Resolver) ResolveCrossRepo() int { return 0 }

// ResolveSpeculativeDispatch creates speculative dispatch edges for blind-spot call shapes.
func (r *Resolver) ResolveSpeculativeDispatch() int {
	return passes.ResolveSpeculativeDispatch(r.graph)
}

// SynthesizeExternalCalls creates placeholder nodes for external calls.
func (r *Resolver) SynthesizeExternalCalls() int { return passes.SynthesizeExternalCalls(r.graph) }

// BindBareNames resolves bare identifier references to their definitions.
func (r *Resolver) BindBareNames() int { return passes.BindBareNameScopeRefs(r.graph) }

// RebindReceivers re-resolves method calls after receiver types are inferred.
func (r *Resolver) RebindReceivers() int { return passes.ResolveMethodCallRebind(r.graph) }
