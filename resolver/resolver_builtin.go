package resolver

import (
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/resolver/core"
)

// globalRegistry 是包级全局插件注册表，供各插件在 init() 中注册。
// Resolver.New() 创建实例时会复制此注册表中的插件到实例的 registry 中。
var globalRegistry = core.NewRegistry()

// RegisterBuiltinEdgeResolver 注册一个内置的边解析器（init 时调用）。
func RegisterBuiltinEdgeResolver(er core.EdgeResolver) {
	globalRegistry.RegisterEdgeResolver(er)
}

// RegisterBuiltinPostProcessor 注册一个内置的后处理器（init 时调用）。
func RegisterBuiltinPostProcessor(pp core.PostProcessor) {
	globalRegistry.RegisterPostProcessor(pp)
}

// initBuiltinPlugins 将全局注册表中的插件复制到 Resolver 实例的 registry 中。
func initBuiltinPlugins(r *Resolver) {
	if r.registry == nil {
		return
	}
	for _, er := range globalRegistry.EdgeResolvers() {
		r.registry.RegisterEdgeResolver(er)
	}
	for _, pp := range globalRegistry.PostProcessors() {
		r.registry.RegisterPostProcessor(pp)
	}
}

// applyBuiltinIfKnown routes an unresolvable method call to the
// built-in stub (`builtin::<lang>::<category>::<method>`) when the
// caller's language and the method name are both in our lookup tables.
// Returns true when the edge was rewritten; caller should skip its
// Unresolved increment in that case.
func (r *Resolver) applyBuiltinIfKnown(e *basetypes.Edge, methodName string, stats *ResolveStats) bool {
	lang := langFromFilePath(e.FilePath)
	if lang == "" {
		return false
	}
	category, ok := classifyBuiltin(methodName, lang)
	if !ok {
		return false
	}
	e.To = basetypes.StubID(r.callerRepoPrefix(e), basetypes.StubKindBuiltin, lang, category, methodName)
	stats.External++
	return true
}
