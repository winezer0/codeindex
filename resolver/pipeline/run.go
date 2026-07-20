// Package pipeline 编排 Phase3 resolver 图级解析。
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

// Input 表示 Phase3 resolver 所需上下文。
type Input struct {
	Graph               graph_store.Store
	Resolver            *resolver.Resolver
	WorkspaceMembership WorkspaceMembership
	LSPHelper           any
}

// Result 表示 Phase3 resolver 执行结果。
type Result struct {
	Resolver *resolver.Resolver
	Resolved int
}

// Run 执行本仓库跨文件图级解析，不包含外部语义增强。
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

// RunCrossRepoFinalize 执行多仓库全局解析收尾，仅处理跨仓库绑定和全局守卫。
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
