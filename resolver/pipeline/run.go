// Package pipeline orchestrates Phase3 resolver graph-level resolution.
package pipeline

import (
	"context"
	"time"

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
	Context             context.Context
	Graph               graph_store.Store
	Resolver            *resolver.Resolver
	WorkspaceMembership WorkspaceMembership
	LSPHelper           any
}

// Result represents the Phase3 resolver execution result.
type Result struct {
	Resolver *resolver.Resolver
	Resolved int
	Passes   []PassTiming
}

// PassTiming describes one Phase 3 resolver pass duration.
type PassTiming struct {
	Name     string
	Elapsed  time.Duration
	Resolved int
}

// Run executes cross-file graph-level resolution for this repository, excluding external semantic enhancement.
func Run(input Input) Result {
	if input.Graph == nil {
		return Result{}
	}
	ctx := input.Context
	if ctx == nil {
		ctx = context.Background()
	}
	r := input.Resolver
	if r == nil {
		r = resolver.New(input.Graph)
	} else {
		r.SetGraph(input.Graph)
	}
	r.SetContext(ctx)
	if input.WorkspaceMembership != nil {
		r.SetWorkspaceMembership(resolver.WorkspaceMembership(input.WorkspaceMembership))
	}
	if input.LSPHelper != nil {
		r.SetLSPHelper(input.LSPHelper)
	}
	// Resolver passes mutate shared edge targets and nested node metadata. A
	// MultiIndexer may build several repository Indexers over one graph, so the
	// complete resolution round must be serialized by the backend-owned lock.
	mu := input.Graph.ResolveMutex()
	mu.Lock()
	defer mu.Unlock()

	result := Result{Resolver: r}
	runPass := func(name string, pass func() int) {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		resolved := pass()
		result.Resolved += resolved
		result.Passes = append(result.Passes, PassTiming{Name: name, Elapsed: time.Since(started), Resolved: resolved})
	}
	runPass("resolve_unresolved", r.ResolveAll)
	runPass("materialize_params", func() int { dataflow.MaterializeParams(ctx, input.Graph); return 0 })
	runPass("infer_implements", r.InferImplements)
	runPass("infer_overrides", r.InferOverrides)
	runPass("bind_bare_names", r.BindBareNames)
	runPass("rebind_receivers", r.RebindReceivers)
	runPass("synthesize_external_calls", r.SynthesizeExternalCalls)
	runPass("resolve_post_external_calls", r.ResolveAll)
	runPass("rebind_receiver_calls", r.RebindReceiverCalls)
	runPass("normalize_external_call_provenance", r.NormalizeExternalCallProvenance)
	runPass("resolve_post_rebind", r.ResolveAll)
	runPass("resolve_language_builtins", func() int { return passes.ResolveLanguageBuiltins(ctx, r.Graph()) })

	cr := crossrepo.NewCrossRepoResolverWithContext(ctx, r.Graph())
	if ctx.Err() != nil {
		return result
	}
	if input.WorkspaceMembership != nil {
		cr.SetWorkspaceMembership(func(repoPrefix string) string {
			return input.WorkspaceMembership(repoPrefix)
		})
	}
	runPass("resolve_cross_repo", cr.ResolveAll)
	runPass("resolve_speculative_dispatch", r.ResolveSpeculativeDispatch)
	runPass("guard_cross_package_calls", func() int { return passes.GuardCrossPackageCalls(r.Graph()) })
	return result
}

// RunCrossRepoFinalize performs multi-repository global resolution finalization, handling only cross-repo binding and global guards.
func RunCrossRepoFinalize(input Input) Result {
	if input.Graph == nil {
		return Result{}
	}
	ctx := input.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return Result{Resolver: input.Resolver}
	}
	mu := input.Graph.ResolveMutex()
	mu.Lock()
	defer mu.Unlock()
	cr := crossrepo.NewCrossRepoResolverWithContext(ctx, input.Graph)
	if input.WorkspaceMembership != nil {
		cr.SetWorkspaceMembership(func(repoPrefix string) string {
			return input.WorkspaceMembership(repoPrefix)
		})
	}
	if err := ctx.Err(); err != nil {
		return Result{Resolver: input.Resolver}
	}
	total := cr.ResolveAll()
	total += passes.GuardCrossPackageCalls(input.Graph)
	return Result{Resolver: input.Resolver, Resolved: total}
}
