// Package pipeline orchestrates Phase3 resolver graph-level resolution.
package pipeline

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/codeindex/resolver/crossrepo"
	"github.com/winezer0/codeindex/resolver/dataflow"
	"github.com/winezer0/codeindex/resolver/passes"
)

// WorkspaceMembership maps a repo prefix to its workspace ID.
type WorkspaceMembership func(repoPrefix string) string

// Input represents the context required by the Phase3 resolver.
type Input struct {
	Graph               graph_store.Store
	Resolver            *resolver.Resolver
	WorkspaceMembership WorkspaceMembership
	LSPHelper           any
}

// Result represents the Phase3 resolver execution result.
type Result struct {
	Resolver *resolver.Resolver
	Resolved int
}

// Run executes cross-file graph-level resolution for this repository, excluding external semantic enhancement.
func Run(input Input) Result {
	if input.Graph == nil {
		return Result{}
	}
	r := input.Resolver
	if r == nil {
		r = resolver.New(input.Graph)
	} else {
		r.SetGraph(input.Graph)
	}
	if input.WorkspaceMembership != nil {
		r.SetWorkspaceMembership(resolver.WorkspaceMembership(input.WorkspaceMembership))
	}
	if input.LSPHelper != nil {
		r.SetLSPHelper(input.LSPHelper)
	}

	total := 0
	total += r.ResolveAll()
	dataflow.MaterializeParams(input.Graph)
	total += r.InferImplements()
	total += r.InferOverrides()
	total += r.BindBareNames()
	total += r.RebindReceivers()
	total += r.SynthesizeExternalCalls()
	total += passes.ResolveLanguageBuiltins(r.Graph())

	cr := crossrepo.NewCrossRepoResolver(r.Graph())
	if input.WorkspaceMembership != nil {
		cr.SetWorkspaceMembership(func(repoPrefix string) string {
			return input.WorkspaceMembership(repoPrefix)
		})
	}
	total += cr.ResolveAll()
	total += r.ResolveSpeculativeDispatch()
	total += passes.GuardCrossPackageCalls(r.Graph())
	return Result{Resolver: r, Resolved: total}
}

// RunCrossRepoFinalize performs multi-repository global resolution finalization, handling only cross-repo binding and global guards.
func RunCrossRepoFinalize(input Input) Result {
	if input.Graph == nil {
		return Result{}
	}
	cr := crossrepo.NewCrossRepoResolver(input.Graph)
	if input.WorkspaceMembership != nil {
		cr.SetWorkspaceMembership(func(repoPrefix string) string {
			return input.WorkspaceMembership(repoPrefix)
		})
	}
	total := cr.ResolveAll()
	total += passes.GuardCrossPackageCalls(input.Graph)
	return Result{Resolver: input.Resolver, Resolved: total}
}
