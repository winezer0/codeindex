// Package passes 提供 resolver2 的后处理 pass 插件。
//
// external_calls.go 包含两个职责：
//  1. Go 外部调用归属（attributeGoExternalCalls）——为 Go 语言中未索引的
//     std:: / dep:: / ext:: 外部调用目标物化 KindModule + KindFunction 节点。
//  2. 多语言外部调用合成（SynthesizeExternalCalls）——为未索引的第三方库调用
//     物化 external-call:: 占位节点，使调用链遍历可保留跨系统跳转。
package passes

import (
	"iter"
	"path"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/stdlib"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// =============================================================================
// Entry: AttributeGoExternalCalls — resolver2 插件入口
// =============================================================================

// AttributeGoExternalCalls 为 Go 语言图中所有指向外部包（stdlib / dep / ext）的
// 边目标物化 KindModule 和 KindFunction 节点及 EdgeMemberOf 关联，使
// find_usages 可以通过图节点查询"代码库中所有调用 json.Marshal 的函数"。
// 返回新增节点与边的总数。
func AttributeGoExternalCalls(g graph_store.Store) int {
	return attributeGoExternalCalls(g)
}

// NewAttributeGoExternalCallsResolver 将 AttributeGoExternalCalls 包装为
// resolver2 可注册的 core.Resolver 插件。
func NewAttributeGoExternalCallsResolver() core.Resolver {
	return core.NewNamedResolver("attribute-go-external-calls", core.ResolverFunc(AttributeGoExternalCalls))
}

// =============================================================================
// Go 外部调用归属 (from resolver/external_call_attribution.go)
// =============================================================================

// attributeGoExternalCalls 遍历图中所有指向外部前缀（std:: / dep:: / ext::）
// 的边，为每个唯一的 (importPath, symbol) 对物化 KindFunction 节点，并为每个
// import path 物化共享的 KindModule 父节点。所有 AddNode / AddEdge 调用基于
// ID 幂等，重复执行为无操作。
func attributeGoExternalCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	if !storeHasLanguage(g, "go") {
		return 0
	}

	type extKey struct {
		repoPrefix, prefix, importPath, symbol string
	}
	seen := map[extKey]struct{}{}
	depEdgesScan := func(kind basetypes.EdgeKind) {
		for e := range g.EdgesByKind(kind) {
			if e.To == "" {
				continue
			}
			prefix, importPath, symbol := splitGoExternalTarget(e.To)
			if prefix == "" {
				continue
			}
			seen[extKey{basetypes.GetPkgName(e.To), prefix, importPath, symbol}] = struct{}{}
		}
	}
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
		depEdgesScan(k)
	}
	if len(seen) == 0 {
		return 0
	}

	added := 0
	type modKey struct{ repoPrefix, importPath string }
	modules := map[modKey]string{}
	for k := range seen {
		key := modKey{repoPrefix: k.repoPrefix, importPath: k.importPath}
		moduleID, ok := modules[key]
		if !ok {
			moduleID = basetypes.MakeToNodeMODULE("go", lastImportSegment(k.importPath), k.importPath, "").ToString()
			modules[key] = moduleID
			role := "external"
			switch k.prefix {
			case "std::":
				role = "stdlib"
			case "dep::":
				role = "dep"
			}
			g.AddNode(&basetypes.Node{
				ID:       moduleID,
				Kind:     basetypes.KindModule,
				Name:     lastImportSegment(k.importPath),
				Language: "go",
				Meta: map[string]any{
					"ecosystem":   "go",
					"role":        role,
					"import_path": k.importPath,
				},
			})
			added++
		}
		var symbolID string
		switch k.prefix {
		case "std::":
			symbolID = basetypes.MakeToNodeBASE("go", k.symbol, k.importPath).ToString()
		default:
			symbolID = basetypes.ToNode{
				NodeKind:   basetypes.KindFunction,
				Name:       k.symbol,
				PkgName:    k.importPath,
				Source:     basetypes.SourceExt,
				Language:   "go",
				IsResolved: true,
			}.ToString()
		}
		g.AddNode(&basetypes.Node{
			ID:       symbolID,
			Kind:     basetypes.KindFunction,
			Name:     k.symbol,
			Language: "go",
			Meta: map[string]any{
				"is_external": true,
				"module_path": k.importPath,
				"module_role": map[string]string{
					"std::": "stdlib",
					"dep::": "dep",
					"ext::": "external",
				}[k.prefix],
			},
		})
		added++
		g.AddEdge(&basetypes.Edge{
			From:   symbolID,
			To:     moduleID,
			Kind:   basetypes.EdgeMemberOf,
			Origin: basetypes.OriginASTResolved,
		})
		added++
	}
	return added
}

// splitGoExternalTarget 识别 resolveExtern 生成的三种外部目标前缀，
// 返回 (prefix, importPath, symbol)。不识别的目标返回 ("", "", "")。
//
//	std::  → stdlib（含带 repo 前缀的 stdlib stub）
//	dep::  → third-party dep
//	ext::  → 外部符号（无 symbol 的 import-only 目标也可能只有 importPath）
func splitGoExternalTarget(target string) (prefix, importPath, symbol string) {
	var body string
	switch {
	case basetypes.IsStdlibSource(target):
		prefix = "std::"
		body = basetypes.GetPkgName(target)
	case basetypes.IsExternalSource(target):
		prefix = "ext::"
		body = basetypes.GetPkgName(target)
	case strings.HasPrefix(target, "dep::"):
		prefix = "dep::"
		body = strings.TrimPrefix(target, prefix)
	case strings.HasPrefix(target, "ext::"):
		prefix = "ext::"
		body = strings.TrimPrefix(target, prefix)
	default:
		return "", "", ""
	}
	sep := strings.LastIndex(body, "::")
	if sep < 0 {
		return prefix, body, ""
	}
	return prefix, body[:sep], body[sep+2:]
}

// lastImportSegment 返回导入路径最后一段，用作 KindModule 节点的 Name。
// "github.com/stretchr/testify/assert" → "assert", "fmt" → "fmt"
func lastImportSegment(importPath string) string {
	if importPath == "" {
		return ""
	}
	return path.Base(importPath)
}

// =============================================================================
// 多语言外部调用合成 (from resolver/external_calls.go)
// =============================================================================

// externalCallPrefix 是合成外部调用节点的占位符命名空间。
const externalCallPrefix = "external-call::"

// SynthesizeExternalCalls 为每条落在未索引外部包上的调用/引用边物化一个合成
// 占位节点，并将边重定向到该节点。enabled 为 opt-in 开关；关闭时为空操作。
// 返回重定向到合成节点的调用边数量。
func SynthesizeExternalCalls(g graph_store.Store, enabled bool) int {
	if g == nil || !enabled {
		return 0
	}
	return synthesizeExternalCalls(g, func() []*basetypes.Edge { return externalCallCandidateEdges(g) })
}

// SynthesizeExternalCallsForFiles 是 SynthesizeExternalCalls 的增量版本：
// 仅为给定变更文件的外出边物化 external-call 节点。
func SynthesizeExternalCallsForFiles(g graph_store.Store, enabled bool, files []string) int {
	if g == nil || !enabled || len(files) == 0 {
		return 0
	}
	return synthesizeExternalCalls(g, func() []*basetypes.Edge { return externalCallCandidateEdgesForFiles(g, files) })
}

// synthesizeExternalCalls 是物化核心：collect 在 resolve 锁内运行并返回候选边，
// 每条真正的 external terminal 获得共享的 per-(ecosystem, importPath) 节点，
// 边被重定向到该节点。
func synthesizeExternalCalls(g graph_store.Store, collect func() []*basetypes.Edge) int {
	mu := g.ResolveMutex()
	mu.Lock()
	defer mu.Unlock()

	synthesized := 0
	var reindexBatch []graph_store.EdgeReindex
	type candidate struct {
		edge                  *basetypes.Edge
		ecosystem, importPath string
	}
	var candidates []candidate
	fromIDSet := map[string]struct{}{}
	for _, e := range collect() {
		if e == nil {
			continue
		}
		if strings.HasPrefix(e.To, externalCallPrefix) {
			synthesized++
			continue
		}
		ecosystem, importPath, ok := parseExternalCallTarget(e.To)
		if !ok {
			continue
		}
		candidates = append(candidates, candidate{edge: e, ecosystem: ecosystem, importPath: importPath})
		if e.From != "" {
			fromIDSet[e.From] = struct{}{}
		}
	}
	fromList := make([]string, 0, len(fromIDSet))
	for id := range fromIDSet {
		fromList = append(fromList, id)
	}
	callerNodes := g.GetNodesByIDs(fromList)

	for _, c := range candidates {
		e := c.edge
		callerLang := ""
		if from := callerNodes[e.From]; from != nil && from.Language != "" {
			callerLang = from.Language
		} else {
			callerLang = langFamilyFromExt(e.SourceFile)
		}
		if isLanguageStdlib(callerLang, c.importPath) {
			continue
		}

		nodeID := externalCallNodeID(c.ecosystem, c.importPath)
		if g.GetNode(nodeID) == nil {
			g.AddNode(newExternalCallNode(nodeID, c.ecosystem, c.importPath, callerLang))
		}

		oldTo := e.To
		e.To = nodeID
		e.Origin = basetypes.OriginTextMatched
		e.Confidence = 0.5
		e.ConfidenceLabel = "EXTRACTED"
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		e.Meta["external_call"] = true
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
		synthesized++
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return synthesized
}

// externalCallCandidateEdges 返回目标为未索引外部包终端或已合成节点的调用/引用边。
func externalCallCandidateEdges(g graph_store.Store) []*basetypes.Edge {
	if cap, ok := g.(graph_store.ExternalCallCandidates); ok {
		return cap.ExternalCallCandidateEdges()
	}
	var out []*basetypes.Edge
	for e := range edgesByKinds(g, []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeReferences}) {
		if e != nil && isExternalCandidateTarget(e.To) {
			out = append(out, e)
		}
	}
	return out
}

// externalCallCandidateEdgesForFiles 返回指定文件中出发的 external-terminal 调用/引用边。
func externalCallCandidateEdgesForFiles(g graph_store.Store, files []string) []*basetypes.Edge {
	idSet := make(map[string]struct{})
	var ids []string
	for _, f := range files {
		for _, n := range g.GetFileNodes(f) {
			if n == nil {
				continue
			}
			if _, seen := idSet[n.ID]; seen {
				continue
			}
			idSet[n.ID] = struct{}{}
			ids = append(ids, n.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var out []*basetypes.Edge
	for _, edges := range g.GetOutEdgesByNodeIDs(ids) {
		for _, e := range edges {
			if e == nil {
				continue
			}
			if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeReferences {
				continue
			}
			if isExternalCandidateTarget(e.To) {
				out = append(out, e)
			}
		}
	}
	return out
}

// isExternalCandidateTarget 判断目标字符串是否为 synthesizeExternalCalls 关注的
// 外部包终端或已物化的 external-call:: 节点。
func isExternalCandidateTarget(to string) bool {
	if strings.HasPrefix(to, externalCallPrefix) {
		return true
	}
	_, _, ok := parseExternalCallTarget(to)
	return ok
}

// parseExternalCallTarget 识别 resolver 将未索引外部调用落到书签字符串终端的
// 三种格式（统一 ID 格式），提取 (ecosystem, importPath)。
// 返回 ok=false 表示不是外部调用目标。
func parseExternalCallTarget(target string) (ecosystem, importPath string, ok bool) {
	switch {
	case basetypes.IsStdlibSource(target):
		path := importPathOfExtern(basetypes.GetPkgName(target))
		if path == "" {
			return "", "", false
		}
		return "stdlib", path, true
	case basetypes.IsExternalSource(target):
		path := importPathOfExtern(basetypes.GetPkgName(target))
		if path == "" {
			return "", "", false
		}
		return "dep", path, true
	}
	return "", "", false
}

// importPathOfExtern 去掉 `<importPath>::<symbol>` 结尾的 `::<symbol>` 部分。
func importPathOfExtern(s string) string {
	i := strings.LastIndex(s, "::")
	if i < 0 {
		return ""
	}
	return s[:i]
}

// externalCallNodeID 返回 per-(ecosystem, importPath) 合成节点的确定性 ID。
func externalCallNodeID(ecosystem, importPath string) string {
	return externalCallPrefix + ecosystem + "::" + importPath
}

// newExternalCallNode 为未索引外部包构建合成占位节点。
func newExternalCallNode(nodeID, ecosystem, importPath, callerLang string) *basetypes.Node {
	return &basetypes.Node{
		ID:       nodeID,
		Kind:     basetypes.KindModule,
		Name:     importPath,
		QualName: importPath,
		FilePath: externalCallPrefix + ecosystem + ":" + importPath,
		Language: callerLang,
		Meta: map[string]any{
			"synthetic":     true,
			"external_call": true,
			"import_path":   importPath,
			"ecosystem":     ecosystem,
		},
	}
}

// langFamilyFromExt 将文件扩展名映射为节点 Language 标签。
func langFamilyFromExt(p string) string {
	switch filepath.Ext(p) {
	case ".go":
		return "go"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	}
	return ""
}

// isLanguageStdlib 判断 importPath 是否属于指定语言的标准库。
func isLanguageStdlib(lang, importPath string) bool {
	return stdlib.IsStdLib(lang, importPath)
}

// =============================================================================
// 共享工具函数
// =============================================================================

// edgesByKinds 按多类边类型迭代边，优先使用后端的 EdgesByKindsScanner 下沉能力。
func edgesByKinds(g graph_store.Store, kinds []basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	if scan, ok := g.(graph_store.EdgesByKindsScanner); ok {
		return scan.EdgesByKinds(kinds)
	}
	return func(yield func(*basetypes.Edge) bool) {
		for _, k := range kinds {
			for e := range g.EdgesByKind(k) {
				if !yield(e) {
					return
				}
			}
		}
	}
}

// storeHasLanguage 检测存储中是否包含指定语言的节点。
func storeHasLanguage(g graph_store.Store, lang string) bool {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang)
	}
	return true
}
