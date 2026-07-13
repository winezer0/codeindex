// Package passes 提供 resolver2 的后处理 pass 插件。
//
// resolve_edge.go 包含 resolveEdge 主管线和所有逐边解析辅助函数。
package passes

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// ──────────────────────────── resolveEdge ────────────────────────────

// resolveEdge 将单条未解析边绑定到图节点。
func resolveEdge(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, stats *core.ResolveStats) (oldTo string, changed bool) {
	oldTo = e.To
	target := repoutils.UnresolvedName(e.To)
	if target == "" {
		target = strings.TrimPrefix(e.To, unresolvedPrefix)
	}

	switch {
	case strings.HasPrefix(target, "grpc::"):
		// gRPC client-stub 占位符 — 由 graph-wide pass 处理
		return oldTo, false
	case strings.HasPrefix(target, "pyrel::"):
		// Python 相对导入占位符 — 由 resolveRelativeImports pass 处理
		return oldTo, false
	case strings.HasPrefix(target, "import::"):
		resolveImport(g, ctx, e, strings.TrimPrefix(target, "import::"), stats)
	case strings.HasPrefix(target, "extern::"):
		resolveExtern(g, ctx, e, strings.TrimPrefix(target, "extern::"), stats)
	case e.Kind == basetypes.EdgeExtends || e.Kind == basetypes.EdgeImplements ||
		e.Kind == basetypes.EdgeComposes || e.Kind == basetypes.EdgeReturns ||
		e.Kind == basetypes.EdgeTypedAs:
		resolveTypeRef(g, ctx, e, target, stats)
	case strings.HasPrefix(target, "*.") &&
		(e.Kind == basetypes.EdgeWrites || e.Kind == basetypes.EdgeReads):
		fieldName := strings.TrimPrefix(target, "*.")
		if !resolveFieldRef(g, ctx, e, fieldName, stats) {
			before := e.To
			resolveMethodCall(g, ctx, e, fieldName, stats)
			if e.Kind == basetypes.EdgeReads && e.To != before {
				e.Kind = basetypes.EdgeReferences
			}
		}
	case strings.HasPrefix(target, "*."):
		resolveMethodCall(g, ctx, e, strings.TrimPrefix(target, "*."), stats)
	case e.Kind == basetypes.EdgeProvides || e.Kind == basetypes.EdgeConsumes:
		resolveTokenRef(g, ctx, e, target, stats)
	default:
		if e.Kind == basetypes.EdgeInstantiates || e.Kind == basetypes.EdgeReferences {
			resolveTypeOrFunc(g, ctx, e, target, stats)
		} else {
			before := e.To
			resolveFunctionCall(g, ctx, e, target, stats)
			if e.Kind == basetypes.EdgeReads && e.To != before {
				if n := ctx.getNode(g, e.To); n != nil &&
					(n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod) {
					e.Kind = basetypes.EdgeReferences
				}
			}
		}
	}

	return oldTo, e.To != oldTo
}

// ──────────────────────────── 解析辅助函数 ────────────────────────────

// resolveTypeRef 解析类型层次边到 KindType/KindInterface 节点。
func resolveTypeRef(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, name string, stats *core.ResolveStats) {
	name = strings.TrimPrefix(name, "*.")
	callerRepo := callerPkgName(g, e)
	candidates := ctx.findNodesByNameInRepo(g, name, callerRepo)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}
	callerDir := filepath.Dir(e.SourceFile)

	for _, c := range candidates {
		if (c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface) &&
			filepath.Dir(c.FilePath) == callerDir {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	stats.Unresolved++
}

// resolveFieldRef 解析字段读/写边到 KindField 节点。
// 返回 true 表示已找到字段候选；false 表示应回退到方法解析。
func resolveFieldRef(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, fieldName string, stats *core.ResolveStats) bool {
	receiverType := edgeReceiverType(e)
	candidates := ctx.findNodesByNameInRepo(g, fieldName, callerPkgName(g, e))
	if len(candidates) == 0 {
		return false
	}
	callerDir := filepath.Dir(e.SourceFile)

	if receiverType != "" {
		for _, c := range candidates {
			if c.Kind == basetypes.KindField &&
				filepath.Dir(c.FilePath) == callerDir &&
				nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.95
				stats.Resolved++
				return true
			}
		}
		for _, c := range candidates {
			if c.Kind == basetypes.KindField && nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.85
				stats.Resolved++
				return true
			}
		}
	}

	if callerNode := ctx.getNode(g, e.From); callerNode != nil && callerNode.Kind == basetypes.KindMethod {
		callerRecv := nodeReceiverType(callerNode)
		if callerRecv != "" {
			for _, c := range candidates {
				if c.Kind == basetypes.KindField && nodeReceiverType(c) == callerRecv {
					e.To = c.ID
					e.Confidence = 0.85
					stats.Resolved++
					return true
				}
			}
		}
	}

	for _, c := range candidates {
		if c.Kind == basetypes.KindField && filepath.Dir(c.FilePath) == callerDir {
			e.To = c.ID
			e.Confidence = 0.6
			stats.Resolved++
			return true
		}
	}
	return false
}

// resolveMethodCall 解析方法调用边。
func resolveMethodCall(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, methodName string, stats *core.ResolveStats) {
	rawCandidates := ctx.findNodesByNameInRepo(g, methodName, callerPkgName(g, e))
	if len(rawCandidates) == 0 {
		if applyBuiltinIfKnown(e, methodName, stats) {
			return
		}
		stats.Unresolved++
		return
	}

	candidates := filterByReachability(ctx, e.SourceFile, rawCandidates)

	callerDir := filepath.Dir(e.SourceFile)
	receiverType := edgeReceiverType(e)

	if receiverType != "" {
		// 同目录 + 精确接收者类型
		for _, c := range candidates {
			if c.Kind == basetypes.KindMethod &&
				filepath.Dir(c.FilePath) == callerDir &&
				nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.95
				stats.Resolved++
				return
			}
		}
		// 任意目录 + 精确接收者类型
		for _, c := range candidates {
			if c.Kind == basetypes.KindMethod && nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.85
				stats.Resolved++
				return
			}
		}
	}

	// 从调用方节点推断接收者类型
	callerNode := ctx.getNode(g, e.From)
	if callerNode != nil && callerNode.Kind == basetypes.KindMethod {
		callerRecv := nodeReceiverType(callerNode)
		if callerRecv != "" {
			for _, c := range candidates {
				if c.Kind == basetypes.KindMethod &&
					filepath.Dir(c.FilePath) == callerDir &&
					nodeReceiverType(c) == callerRecv {
					e.To = c.ID
					e.Confidence = 0.9
					stats.Resolved++
					return
				}
			}
			for _, c := range candidates {
				if c.Kind == basetypes.KindMethod && nodeReceiverType(c) == callerRecv {
					e.To = c.ID
					e.Confidence = 0.8
					stats.Resolved++
					return
				}
			}
		}
	}

	// 局部性回退
	var sameDirMethod, sameDirFunc, anyMethod, anyFunc *basetypes.Node
	for _, c := range candidates {
		switch c.Kind {
		case basetypes.KindMethod:
			if filepath.Dir(c.FilePath) == callerDir && sameDirMethod == nil {
				sameDirMethod = c
			}
			if anyMethod == nil {
				anyMethod = c
			}
		case basetypes.KindFunction:
			if filepath.Dir(c.FilePath) == callerDir && sameDirFunc == nil {
				sameDirFunc = c
			}
			if anyFunc == nil {
				anyFunc = c
			}
		}
	}

	if sameDirMethod != nil {
		e.To = sameDirMethod.ID
		stats.Resolved++
		return
	}
	if anyMethod != nil {
		e.To = anyMethod.ID
		stats.Resolved++
		return
	}
	if sameDirFunc != nil {
		e.To = sameDirFunc.ID
		stats.Resolved++
		return
	}
	if anyFunc != nil {
		e.To = anyFunc.ID
		stats.Resolved++
		return
	}

	if applyBuiltinIfKnown(e, methodName, stats) {
		return
	}
	stats.Unresolved++
}

// resolveFunctionCall 解析函数调用边。
func resolveFunctionCall(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, funcName string, stats *core.ResolveStats) {
	callerRepo := callerPkgName(g, e)
	candidates := ctx.findNodesByNameInRepo(g, funcName, callerRepo)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerDir := filepath.Dir(e.SourceFile)
	filter := core.MatchKindsInDir(callerDir, basetypes.KindFunction, basetypes.KindMethod)
	if c := core.FirstCandidate(candidates, filter); c != nil {
		e.To = c.ID
		stats.Resolved++
		return
	}

	filter = core.MatchKinds(basetypes.KindFunction, basetypes.KindMethod)
	if c := core.FirstCandidate(candidates, filter); c != nil {
		e.To = c.ID
		stats.Resolved++
		return
	}

	stats.Unresolved++
}

// resolveTokenRef 解析 EdgeProvides/EdgeConsumes 边到 DI token。
func resolveTokenRef(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, name string, stats *core.ResolveStats) {
	candidates := ctx.findNodesByNameInRepo(g, name, callerPkgName(g, e))
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}
	callerDir := filepath.Dir(e.SourceFile)
	for _, c := range candidates {
		if filepath.Dir(c.FilePath) == callerDir {
			e.To = c.ID
			e.Confidence = 0.9
			stats.Resolved++
			return
		}
	}
	e.To = candidates[0].ID
	e.Confidence = 0.7
	stats.Resolved++
}

// resolveTypeOrFunc 解析可能为类型或函数的引用边。
func resolveTypeOrFunc(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, name string, stats *core.ResolveStats) {
	callerRepo := callerPkgName(g, e)
	candidates := ctx.findNodesByNameInRepo(g, name, callerRepo)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerDir := filepath.ToSlash(filepath.Dir(e.SourceFile))

	for _, c := range candidates {
		if (c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface) &&
			filepath.ToSlash(filepath.Dir(c.FilePath)) == callerDir {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindFunction || c.Kind == basetypes.KindMethod {
			if filepath.ToSlash(filepath.Dir(c.FilePath)) == callerDir {
				e.To = c.ID
				stats.Resolved++
				return
			}
		}
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindFunction || c.Kind == basetypes.KindMethod {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}

	stats.Unresolved++
}

// ──────────────────────────── 内建方法 ────────────────────────────

// applyBuiltinIfKnown 将无法解析的方法调用路由到内建桩。
func applyBuiltinIfKnown(e *basetypes.Edge, methodName string, stats *core.ResolveStats) bool {
	lang := langFromFilePath(e.SourceFile)
	if lang == "" {
		return false
	}
	category, ok := classifyBuiltin(methodName, lang)
	if !ok {
		return false
	}
	tn := basetypes.MakeToNodeBUILTIN(lang, methodName)
	tn.PkgName = category
	e.To = tn.ToString()
	stats.External++
	return true
}
