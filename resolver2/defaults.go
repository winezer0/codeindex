package resolver2

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/crossrepo"
	"github.com/winezer0/codeindex/resolver2/framework/plugins"
	"github.com/winezer0/codeindex/resolver2/imports"
	"github.com/winezer0/codeindex/resolver2/passes"
)

// registerDefaults 注册所有内置解析组件。
//
// 等效于旧 resolver 的 initBuiltinPlugins + defaultFrameworkSynthesizers + ResolveAll 内部编排。
// 顺序有依赖关系：
//   - 先运行 import/ 解析（相对导入、npm 别名、文件门控）
//   - 再运行 synth/ 框架合成器（依赖 import 解析产出的边）
//   - 最后运行 passes/ 后处理（依赖 synth 产出的边）
func (r *Resolver) registerDefaults() {
	// ── 核心边解析管线（最先运行，解析所有 UNRS::* 占位符）──
	r.Register(
		passes.ResolveAllEdgesPass,
	)

	// ── import/ 子包：导入解析 ──
	r.Register(
		core.ResolverFunc(func(g graph_store.Store) int { imports.ResolveRelativeImports(g); return 0 }),
	)

	// ── synth/ 框架合成器：按依赖顺序排列 ──
	r.Register(
		plugins.NewGRPCStubResolver(),
		plugins.TemporalStubResolver,
		plugins.EventChannelCalls,
		plugins.SwiftObjCBridge,
		plugins.ReactNativeBridge,
		plugins.ExpoModuleBridge,
		plugins.FabricComponents,
		plugins.NewMyBatisResolver(),
		plugins.SQLCallsites,
		plugins.NewStoreFactoryResolver(),
		plugins.NewRustScopeResolver(),
	)

	// ── passes/ 后处理 ──
	r.Register(
		passes.ResolveMethodCallRebindPass,
		passes.NewBareNameBindResolver(),
		passes.GoBuiltinsPass,
		passes.NewAttributeGoExternalCallsResolver(),
	)

	// ── interface/override 推断（在 ResolveAll 之后由 indexer 显式调用，
	//    但也作为注册组件纳入 runInLoop 的统一管理）──
	r.Register(
		passes.InferImplementsPass,
		passes.InferOverridesPass,
	)

	// ── crossrepo/ 跨仓库引用解析（单次全局执行，最后运行）──
	cr := crossrepo.New(r.graph)
	r.Register(
		core.NewNamedResolver("cross-repo", func(g graph_store.Store) int {
			crossrepo.SetGraph(cr, g)
			return crossrepo.ResolveAll(cr).Resolved
		}),
	)
}
