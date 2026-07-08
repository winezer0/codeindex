package dataflow

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// TaintPattern 用于在全图中解析污点源头/汇点匹配规则
// 默认规则：节点名称模糊子串匹配（大小写不敏感）；
// `exact:Name` 前缀开启名称完全精准匹配；
// `path:dir/` 前缀限定仅匹配文件路径以该前缀开头的节点（节点ID中`::`前为文件路径部分）。
type TaintPattern struct {
	Raw       string
	NameMatch func(string) bool
	PathMatch func(string) bool
	KindMatch func(basetypes.NodeKind) bool
}

// ParsePattern 将字符串编译为 TaintPattern 匹配器，支持以下语法规则：
//
//   - "Name"            → 节点名称不区分大小写模糊子串匹配
//   - "exact:Name"      → 节点名称完全精准匹配
//   - "path:dir/"       → 文件路径前缀匹配，名称无额外限制
//   - "kind:function"   → 仅匹配指定类型的节点
//   - "name=… kind=…"   → 多条件组合，空格分隔，逻辑与同时生效
//
// 多个匹配条件全部满足才算命中；空匹配规则不会匹配任何节点。
func ParsePattern(raw string) TaintPattern {
	p := TaintPattern{Raw: raw}
	if strings.TrimSpace(raw) == "" {
		return p
	}
	clauses := strings.Fields(raw)
	for _, c := range clauses {
		switch {
		case strings.HasPrefix(c, "exact:"):
			want := strings.TrimPrefix(c, "exact:")
			p.NameMatch = chainName(p.NameMatch, func(name string) bool {
				return name == want
			})
		case strings.HasPrefix(c, "name:"):
			want := strings.ToLower(strings.TrimPrefix(c, "name:"))
			p.NameMatch = chainName(p.NameMatch, func(name string) bool {
				return strings.Contains(strings.ToLower(name), want)
			})
		case strings.HasPrefix(c, "name="):
			want := strings.ToLower(strings.TrimPrefix(c, "name="))
			p.NameMatch = chainName(p.NameMatch, func(name string) bool {
				return strings.Contains(strings.ToLower(name), want)
			})
		case strings.HasPrefix(c, "path:"):
			want := strings.TrimPrefix(c, "path:")
			p.PathMatch = chainName(p.PathMatch, func(path string) bool {
				return strings.HasPrefix(path, want)
			})
		case strings.HasPrefix(c, "kind:"):
			wantKind := basetypes.NodeKind(strings.TrimPrefix(c, "kind:"))
			p.KindMatch = chainKind(p.KindMatch, func(k basetypes.NodeKind) bool {
				return k == wantKind
			})
		default:
			// Bare token — case-insensitive substring on name.
			want := strings.ToLower(c)
			p.NameMatch = chainName(p.NameMatch, func(name string) bool {
				return strings.Contains(strings.ToLower(name), want)
			})
		}
	}
	return p
}

// Empty 判断表达式是否为空、无任何匹配规则
func (p TaintPattern) Empty() bool {
	return p.Raw == "" || (p.NameMatch == nil && p.PathMatch == nil && p.KindMatch == nil)
}

// matches 判断节点是否全部满足表达式所有匹配规则；未配置的匹配规则自动跳过校验
func (p TaintPattern) matches(n *basetypes.Node) bool {
	if n == nil {
		return false
	}
	if p.NameMatch != nil && !p.NameMatch(n.Name) {
		return false
	}
	if p.PathMatch != nil && !p.PathMatch(n.FilePath) {
		return false
	}
	if p.KindMatch != nil && !p.KindMatch(n.Kind) {
		return false
	}
	return true
}

// chainName 拼接名称匹配条件，多条件逻辑与
func chainName(prev, next func(string) bool) func(string) bool {
	if prev == nil {
		return next
	}
	return func(s string) bool { return prev(s) && next(s) }
}

// chainKind 拼接节点类型匹配条件，多条件逻辑与
func chainKind(prev, next func(basetypes.NodeKind) bool) func(basetypes.NodeKind) bool {
	if prev == nil {
		return next
	}
	return func(k basetypes.NodeKind) bool { return prev(k) && next(k) }
}
