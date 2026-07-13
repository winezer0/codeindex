package imports

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// HasLanguage 报告图存储中是否包含指定语言的节点。
// 在可用时利用存储的 HasLanguage 方法（在磁盘后端上进行经济的 LIMIT-1 探测）；
// 对未实现该方法的存储保守返回 true，以确保语言门控 pass 仍能运行而非被静默跳过。
func HasLanguage(g graph_store.Store, lang string) bool {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang)
	}
	return true
}

// NodesByKindLang 生成指定种类 AND 语言的节点，在存储支持时推送到服务端执行
//（因此只有匹配语言的节点跨越边界），否则使用 NodesByKind + Go 内语言过滤。
func NodesByKindLang(g graph_store.Store, kind basetypes.NodeKind, lang string) iter.Seq[*basetypes.Node] {
	if nl, ok := g.(interface {
		NodesByKindLang(basetypes.NodeKind, string) iter.Seq[*basetypes.Node]
	}); ok {
		return nl.NodesByKindLang(kind, lang)
	}
	return func(yield func(*basetypes.Node) bool) {
		for n := range g.NodesByKind(kind) {
			if n != nil && n.Language == lang {
				if !yield(n) {
					return
				}
			}
		}
	}
}
