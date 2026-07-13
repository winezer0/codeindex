// Package passes 提供 resolver2 的后处理 pass 插件。
//
// builtins.go 将 Go 语言内置函数/类型/常量引用（UNRS::<name>）重写到
// 规范化的 builtin::go::* 节点 ID，并为每个唯一内置物化一个 KindBuiltin 节点。
// 与旧 resolver 中的 go_builtins_attribution.go 语义等价。
package passes

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// goBuiltinFuncs 是 Go 预声明内置函数的完整集合。
// 来源：https://pkg.go.dev/builtin（functions 节）。
// 与语言规范保持同步 — 新增内置函数时在此追加。
var goBuiltinFuncs = map[string]struct{}{
	"append": {}, "cap": {}, "clear": {}, "close": {}, "complex": {},
	"copy": {}, "delete": {}, "imag": {}, "len": {}, "make": {},
	"max": {}, "min": {}, "new": {}, "panic": {}, "print": {},
	"println": {}, "real": {}, "recover": {},
}

// goBuiltinTypes 是 Go 预声明内置类型的完整集合。
// 来源：https://pkg.go.dev/builtin（types 节）。
var goBuiltinTypes = map[string]struct{}{
	"any": {}, "bool": {}, "byte": {}, "comparable": {},
	"complex64": {}, "complex128": {}, "error": {},
	"float32": {}, "float64": {},
	"int": {}, "int8": {}, "int16": {}, "int32": {}, "int64": {},
	"rune": {}, "string": {},
	"uint": {}, "uint8": {}, "uint16": {}, "uint32": {}, "uint64": {},
	"uintptr": {},
}

// goBuiltinConsts 是 Go 预声明常量的集合（true、false、iota、nil）。
// 主要为完整性输出 — true/false 在实际中很少作为未解析边目标出现，
// 因为解析器已在内部处理它们。
var goBuiltinConsts = map[string]struct{}{
	"true": {}, "false": {}, "iota": {}, "nil": {},
}

// =============================================================================
// Entry: AttributeGoBuiltins — resolver2 插件入口
// =============================================================================

// GoBuiltinsPass 将 UNRS::<name> 边中指向 Go 语言精髓的引用重写到
// 规范化 builtin::go::* 节点 ID，并为每个唯一内置物化 KindBuiltin 节点。
//
// ID 命名空间：
//
//	functions: builtin::go::<name>          (append, len, make, ...)
//	types:     builtin::go::type::<name>    (string, int, float64, ...)
//	constants: builtin::go::const::<name>   (true, false, iota, nil)
var GoBuiltinsPass core.Resolver = core.NewNamedResolver(
	"attribute-go-builtins",
	core.ResolverFunc(AttributeGoBuiltins),
)

// AttributeGoBuiltins 将 UNRS::<name> 边中指向 Go 语言精髓的引用重写到
// 规范化 builtin::go::* 节点 ID，并为每个唯一内置物化一个 KindBuiltin 节点，
// 使改写后的边指向真实的图节点而非 rel-table FK 桩。
//
// 返回本次运行改写成功的边数量。
func AttributeGoBuiltins(g graph_store.Store) int {
	// Go-only pass：当图中没有 Go 节点时（如 TS/Python 仓库），跳过全边扫描。
	if !graphHasLanguage(g, "go") {
		return 0
	}
	materialised := map[string]struct{}{}
	var batch []graph_store.EdgeReindex

	// 内置可能作为目标出现的所有边类型。类型系统边
	// (typed_as / returns) 承载类型引用；call / arg-of / value-flow
	// 承载函数或常量引用。
	for _, k := range []basetypes.EdgeKind{
		basetypes.EdgeCalls,
		basetypes.EdgeReferences,
		basetypes.EdgeReads,
		basetypes.EdgeArgOf,
		basetypes.EdgeValueFlow,
		basetypes.EdgeReturnsTo,
		basetypes.EdgeTypedAs,
		basetypes.EdgeReturns,
		basetypes.EdgeInstantiates,
		basetypes.EdgeCaptures,
		basetypes.EdgeThrows,
	} {
		for e := range g.EdgesByKind(k) {
			if old := tryAttributeGoBuiltin(g, e, materialised); old != "" {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: old})
			}
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return len(batch)
}

// =============================================================================
// 核心属性逻辑
// =============================================================================

// tryAttributeGoBuiltin 检查 e.To 是否为未解析边目标，其名称为 Go 内置，
// 且源语言为 Go（源位于 Go 函数/文件内）。匹配时物化目标节点
//（每个唯一 ID 物化一次），改写 e.To，并返回旧的 To 值供批量重新索引。
// 边未修改时返回 ""。
func tryAttributeGoBuiltin(g graph_store.Store, e *basetypes.Edge, materialised map[string]struct{}) string {
	if e == nil {
		return ""
	}
	name := basetypes.ParseUnifiedNodeID(e.To).Name
	if name == "" {
		// 回退：尝试裸 UNRS::<name> 格式
		if !strings.HasPrefix(e.To, "UNRS::") {
			return ""
		}
		name = strings.TrimPrefix(e.To, "UNRS::")
	}
	if name == "" || strings.ContainsAny(name, ".*:#") {
		return ""
	}
	// 仅在源为 Go 代码时属性归属。没有此守卫，
	// 一个 Python 引用名为 `len` 的本地变量会被重定向到 Go 的内置 `len`，
	// 这显然是错误的。
	if !fromIsGo(g, e.From) {
		return ""
	}
	newID, kind, builtinKind := goBuiltinTarget("", name)
	if newID == "" {
		return ""
	}
	if _, ok := materialised[newID]; !ok {
		// AddNode 按 ID 幂等，即使第二个并发 pass 也不会重复写入。
		g.AddNode(&basetypes.Node{
			ID:       newID,
			Kind:     kind,
			Name:     name,
			Language: "go",
			Meta: map[string]any{
				"builtin":      true,
				"builtin_kind": builtinKind,
			},
		})
		materialised[newID] = struct{}{}
	}
	oldTo := e.To
	e.To = newID
	return oldTo
}

// goBuiltinTarget 将裸标识符分类为 Go 精髓之一。
// 返回规范化的 builtin::go:: ID（每个仓库通过 basetypes.ToNode 编码前缀）、
// 要物化的 NodeKind（始终为 KindBuiltin），以及记录所属子空间（func/type/const）
// 的元标记。名称不是 Go 内置时返回 ("", "", "")。
func goBuiltinTarget(repoPrefix, name string) (id string, kind basetypes.NodeKind, builtinKind string) {
	if _, ok := goBuiltinFuncs[name]; ok {
		return basetypes.MakeToNodeBUILTIN("go", name).ToString(), basetypes.KindBuiltin, "func"
	}
	if _, ok := goBuiltinTypes[name]; ok {
		tn := basetypes.MakeToNodeBUILTIN("go", name)
		tn.PkgName = "type"
		return tn.ToString(), basetypes.KindBuiltin, "type"
	}
	if _, ok := goBuiltinConsts[name]; ok {
		tn := basetypes.MakeToNodeBUILTIN("go", name)
		tn.PkgName = "const"
		return tn.ToString(), basetypes.KindBuiltin, "const"
	}
	return "", "", ""
}

// =============================================================================
// 语言守卫
// =============================================================================

// graphHasLanguage 报告底层存储是否包含给定语言的任何节点。
// 在支持该方法的存储上低成本 — LIMIT-1 探测 —（磁盘后端）；
// 不支持时保守返回 true，使受语言守卫的 pass 仍然运行而非静默跳过。
func graphHasLanguage(g graph_store.Store, lang string) bool {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang)
	}
	return true
}

// fromIsGo 报告边的源端点是否位于 Go 代码中。
// 使用 From 的封闭函数（通过与其他 bare-name 绑定相同的后缀剥离辅助函数）
// — Go 是唯一按照 `file.go::Func` 约定、以 `.go` 扩展名的语言 ID 格式，
// 因此基于路径的检查既便宜又可靠。
func fromIsGo(g graph_store.Store, fromID string) bool {
	owner := enclosingFunctionForBinding(fromID, g)
	if owner == "" {
		return false
	}
	if i := strings.Index(owner, "::"); i > 0 {
		// `pkg/foo.go::Func` 形状 — 查看文件扩展名。
		head := owner[:i]
		if strings.HasSuffix(head, ".go") {
			return true
		}
	}
	// 回退：查找 owner 节点并检查其 Language。
	// 更昂贵但覆盖了 ID 不符合 `.go::Func` 模式的边缘情况。
	if n := g.GetNode(owner); n != nil && n.Language == "go" {
		return true
	}
	return false
}
