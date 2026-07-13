package imports

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveRelativeImports 将 Python 和 Dart 的相对导入边重写到它们实际引用的内部 KindFile 节点。
// Go 解析器的 resolveImport / dep-module 桥接目标为语言无关的目录路径，
// 这与 Python 文件词干或 Dart 的 `..` 行走 URI 永远不匹配；
// 没有此 pass，每个相对导入都会作为 `ext::*` 桩落地，
// 后续的模块归因扫描要么忽略它们（Dart），要么错误地归因到以第一个路径段命名的幻影 pypi 包（Python）。
//
// 在主解析循环之后、attributeNonGoModuleImports 之前串行运行，
// 以便任何解析到内部文件的边不再参与 pypi/pub 归因。
// 目标文件不在图中的边保持为 `ext::*`，由模块归因 pass 决定如何处理。
func ResolveRelativeImports(g graph_store.Store) {
	// Python/Dart relative-import resolution only; skip the File-node +
	// edge walk when the graph has neither language.
	if !HasLanguage(g, "python") && !HasLanguage(g, "dart") {
		return
	}
	fileLang := collectFileLanguages(g)
	var reindexBatch []graph_store.EdgeReindex

	// Pre-build a map of every KindFile node's ID.
	fileIDs := make(map[string]struct{}, 1024)
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n != nil && n.ID != "" {
			fileIDs[n.ID] = struct{}{}
		}
	}
	resolvePython := func(stem string) string {
		if !strings.Contains(stem, "/") {
			return ""
		}
		for _, cand := range []string{stem + ".py", stem + "/__init__.py"} {
			if _, ok := fileIDs[cand]; ok {
				return cand
			}
		}
		return ""
	}
	resolveDart := func(importingFile, uri string) string {
		if uri == "" || strings.HasPrefix(uri, "dart:") || strings.HasPrefix(uri, "package:") {
			return ""
		}
		dir := ""
		if i := strings.LastIndex(importingFile, "/"); i >= 0 {
			dir = importingFile[:i]
		}
		target := JoinRelativePath(dir, uri)
		if target == "" {
			return ""
		}
		if _, ok := fileIDs[target]; ok {
			return target
		}
		return ""
	}

	// EdgesByKind pushes the "kind = imports" filter into the store;
	// disk backends only enumerate import edges instead of every
	// edge in the graph.
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		lang, ok := fileLang[e.From]
		if !ok {
			continue
		}
		var path string
		var resolved string
		switch {
		case strings.HasPrefix(e.To, "UNRS::pyrel::"):
			// Python parser-emitted relative-import placeholder.
			// Always resolvable via internal-file lookup.
			path = strings.TrimPrefix(e.To, "UNRS::pyrel::")
			if lang == "python" {
				resolved = resolvePython(path)
			}
		default:
			// Unified format: KindImport with Origin=ext.
			tn := basetypes.ParseUnifiedNodeID(e.To)
			if tn.NodeKind != basetypes.KindImport || tn.Source != basetypes.SourceExt {
				continue
			}
			path = tn.PkgName
			if path == "" {
				continue
			}
			switch lang {
			case "python":
				resolved = resolvePython(path)
			case "dart":
				resolved = resolveDart(e.From, path)
			}
		}
		if resolved == "" {
			// pyrel:: edges that don't find an internal target are
			// downgraded to external so the module-attribution
			// pass + audits don't see the internal marker prefix.
			if strings.HasPrefix(e.To, "UNRS::pyrel::") {
				oldTo := e.To
				e.To = basetypes.ToNode{
					NodeKind:   basetypes.KindImport,
					Name:       path,
					PkgName:    path,
					Source:     basetypes.SourceExt,
					IsResolved: true,
				}.ToString()
				reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			}
			continue
		}
		oldTo := e.To
		e.To = resolved
		e.Origin = basetypes.OriginASTResolved
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
}

// collectFileLanguages walks KindFile nodes once and returns
// (file ID → language) for per-edge dispatch.
func collectFileLanguages(g graph_store.Store) map[string]string {
	out := map[string]string{}
	for n := range g.NodesByKind(basetypes.KindFile) {
		out[n.ID] = n.Language
	}
	return out
}

// JoinRelativePath 将相对 URI 连接到目录上并折叠 `.`/`..` 段。
// 当路径走到仓库根目录之上时返回 ""（我们绝不想静默地落入任意文件）。
func JoinRelativePath(dir, rel string) string {
	var parts []string
	if dir != "" {
		parts = strings.Split(dir, "/")
	}
	for _, seg := range strings.Split(rel, "/") {
		switch seg {
		case "", ".":
			// noop
		case "..":
			if len(parts) == 0 {
				return ""
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "/")
}
