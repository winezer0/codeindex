// Package passes 提供 resolver2 的后处理 pass 插件。
//
// ref.go 将类型引用、字段引用与 DI token 引用解析到同仓库内的节点。
package passes

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveTypeRef 将 extends / implements / composes 边解析到类型或接口节点。
// 它从不接受函数或方法候选 —— 目标为函数的类型层次边总是错误解析。
// 候选节点限制在调用方自己的仓库内；真正的跨仓库父类型留给 CrossRepoResolver 处理。
// 边被解析时返回 true。
func ResolveTypeRef(g graph_store.Store, e *basetypes.Edge, name string) bool {
	// A selector-shaped target (`*.Base`, from an embedded `pkg.Base`)
	// carries no usable package qualifier once it reaches here — strip
	// the `*.` and resolve on the bare type name.
	name = strings.TrimPrefix(name, "*.")
	callerRepo := callerPkgName(g, e)
	candidates := g.FindNodesByNameInRepo(name, callerRepo)
	if len(candidates) == 0 {
		return false
	}
	callerDir := filepath.Dir(e.SourceFile)

	// Prefer a same-directory type / interface (same package).
	for _, c := range candidates {
		if (c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface) &&
			filepath.Dir(c.FilePath) == callerDir {
			e.To = c.ID
			return true
		}
	}
	// Otherwise any same-repo type / interface.
	for _, c := range candidates {
		if c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface {
			e.To = c.ID
			return true
		}
	}
	return false
}

// ResolveFieldRef 在接收者类型已知时将 EdgeWrites/EdgeReads 边定位到 KindField 节点。
// 当选中字段候选时返回 true —— 否则调用方回退到方法解析
//（处理提取器将边标记为写入但运行时目标实际是方法/属性的情况）。
func ResolveFieldRef(g graph_store.Store, e *basetypes.Edge, fieldName string) bool {
	receiverType := edgeReceiverType(e)
	candidates := g.FindNodesByNameInRepo(fieldName, callerPkgName(g, e))
	if len(candidates) == 0 {
		return false
	}
	callerDir := filepath.Dir(e.SourceFile)

	// Pass 1: same-directory + exact-receiver-type field.
	if receiverType != "" {
		for _, c := range candidates {
			if c.Kind == basetypes.KindField &&
				filepath.Dir(c.FilePath) == callerDir &&
				nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.95
				return true
			}
		}
		// Pass 2: exact-receiver-type field, any directory.
		for _, c := range candidates {
			if c.Kind == basetypes.KindField && nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.85
				return true
			}
		}
	}

	// Pass 3: caller is a method on type T, prefer a same-T field.
	if callerNode := g.GetNode(e.From); callerNode != nil && callerNode.Kind == basetypes.KindMethod {
		callerRecv := nodeReceiverType(callerNode)
		if callerRecv != "" {
			for _, c := range candidates {
				if c.Kind == basetypes.KindField && nodeReceiverType(c) == callerRecv {
					e.To = c.ID
					e.Confidence = 0.85
					return true
				}
			}
		}
	}

	// Pass 4: same-directory field of any owner type — last resort
	// before falling through to method resolution.
	for _, c := range candidates {
		if c.Kind == basetypes.KindField && filepath.Dir(c.FilePath) == callerDir {
			e.To = c.ID
			e.Confidence = 0.6
			return true
		}
	}
	return false
}

// ResolveTokenRef 解析指向 DI 注入令牌的 EdgeProvides / EdgeConsume 边的目标。
// 令牌通常声明为 `export const MY_TOKEN = '...'` (KindVariable)。
// 我们按名称查找并接受任何类型，优先同目录匹配，以避免不相关文件中偶然冲突的令牌名拉取虚假边。
// 解析成功时返回 true。
func ResolveTokenRef(g graph_store.Store, e *basetypes.Edge, name string) bool {
	candidates := g.FindNodesByNameInRepo(name, callerPkgName(g, e))
	if len(candidates) == 0 {
		return false
	}
	callerDir := filepath.Dir(e.SourceFile)
	for _, c := range candidates {
		if filepath.Dir(c.FilePath) == callerDir {
			e.To = c.ID
			e.Confidence = 0.9
			return true
		}
	}
	// No same-dir hit: take the first same-repo candidate so find_usages
	// can still surface the relationship. Confidence drops to reflect
	// uncertainty.
	e.To = candidates[0].ID
	e.Confidence = 0.7
	return true
}

// callerPkgName returns the PkgName of the node that owns the edge's From field.
func callerPkgName(g graph_store.Store, e *basetypes.Edge) string {
	fromNode := g.GetNode(e.From)
	if fromNode != nil {
		return fromNode.PkgName
	}
	return ""
}

// edgeReceiverType extracts the receiver_type from Edge.Meta, if present.
func edgeReceiverType(e *basetypes.Edge) string {
	if e.Meta == nil {
		return ""
	}
	if rt, ok := e.Meta["receiver_type"].(string); ok {
		return rt
	}
	return ""
}


