// Package passes 提供 resolver2 的后处理 pass 插件。
//
// resolve_imports.go 包含 import 和 extern 边解析逻辑。
package passes

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/stdlib"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/parser/basetypes"
)

// resolveImport 解析 import::<path> 边到包、文件或依赖目标。
func resolveImport(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, importPath string, stats *core.ResolveStats) {
	callerRepo := callerPkgName(g, e)
	importPath, npmAliased := rewriteNpmAliasImport(ctx.NpmAlias, e.SourceFile, importPath)

	// Pass 0: 限定名精确匹配
	if node := ctx.getNodeByQualName(g, importPath); node != nil {
		e.To = node.ID
		if callerRepo != "" && node.PkgName != "" && node.PkgName != callerRepo {
			e.CrossRepo = true
		}
		stats.Resolved++
		return
	}

	// Pass 1: 目录索引扫描
	var sameRepoNode, crossRepoNode *basetypes.Node
	var sameRepoAll []*basetypes.Node
	consider := func(n *basetypes.Node) {
		if n.Kind != basetypes.KindFile {
			return
		}
		if callerRepo == "" || n.PkgName == callerRepo {
			if sameRepoNode == nil {
				sameRepoNode = n
			}
			sameRepoAll = append(sameRepoAll, n)
			return
		}
		if crossRepoNode == nil &&
			dirMatchesImport(filepath.ToSlash(filepath.Dir(n.FilePath)), importPath) {
			crossRepoNode = n
		}
	}
	if ctx.dirIndex != nil {
		for _, n := range ctx.dirIndex[importPath] {
			consider(n)
		}
		if sameRepoNode == nil {
			for _, n := range ctx.lastDirIndex[lastPathComponent(importPath)] {
				consider(n)
			}
		}
	} else {
		for n := range g.NodesByKind(basetypes.KindFile) {
			dir := filepath.ToSlash(filepath.Dir(n.FilePath))
			if strings.HasSuffix(dir, lastPathComponent(importPath)) || dir == importPath {
				consider(n)
			}
		}
	}

	if sameRepoNode != nil {
		if ws := preferSameWorkspaceFile(ctx.WorkspaceMembers, e.SourceFile, sameRepoAll); ws != nil {
			sameRepoNode = ws
		}
		e.To = sameRepoNode.ID
		stats.Resolved++
		return
	}
	if crossRepoNode != nil {
		e.To = crossRepoNode.ID
		if callerRepo != "" && crossRepoNode.PkgName != "" && crossRepoNode.PkgName != callerRepo {
			e.CrossRepo = true
		}
		stats.Resolved++
		return
	}

	// Pass 2: dep module 桥接
	if depNode := lookupDepModule(ctx, callerRepo, importPath); depNode != nil {
		e.To = depNode.ID
		stats.Resolved++
		return
	}

	// npm 别名回退
	if npmAliased {
		if pkg := npmPackagePrefix(importPath); pkg != "" {
			if node := ctx.getNodeByQualName(g, pkg); node != nil {
				e.To = node.ID
				if callerRepo != "" && node.PkgName != "" && node.PkgName != callerRepo {
					e.CrossRepo = true
				}
				stats.Resolved++
				return
			}
		}
	}

	e.To = basetypes.ToNode{
		NodeKind:   basetypes.KindImport,
		Name:       importPath,
		PkgName:    importPath,
		Source:     basetypes.SourceExt,
		IsResolved: true,
	}.ToString()
	stats.External++
}

// lookupDepModule 从 depModuleIndex 查找匹配的 dep 节点。
func lookupDepModule(ctx *ResolveContext, callerRepo, importPath string) *basetypes.Node {
	for _, entry := range ctx.depModuleIndex[callerRepo] {
		if importPath == entry.modulePath || strings.HasPrefix(importPath, entry.modulePath+"/") {
			return entry.node
		}
	}
	return nil
}

// resolveExtern 处理 "extern::<importPath>::<symbol>" 格式目标。
func resolveExtern(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, spec string, stats *core.ResolveStats) {
	sep := strings.LastIndex(spec, "::")
	if sep < 0 {
		e.To = basetypes.ToNode{
			NodeKind:   basetypes.KindImport,
			Name:       spec,
			Source:     basetypes.SourceExt,
			IsResolved: true,
		}.ToString()
		stats.External++
		return
	}
	importPath := spec[:sep]
	symbol := spec[sep+2:]

	if resolveRelativeImportMember(g, ctx, e, importPath, symbol, stats) {
		return
	}

	callerLang := ""
	if callerNode := g.GetNode(e.From); callerNode != nil {
		callerLang = callerNode.Language
	}

	importedFilePath := resolveImportAliasFromGraph(g, ctx, e.From, importPath)
	callerRepo := callerPkgName(g, e)
	candidates := ctx.findNodesByName(g, symbol)

	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod &&
			c.Kind != basetypes.KindType && c.Kind != basetypes.KindInterface {
			continue
		}
		if importedFilePath != "" {
			if c.FilePath != importedFilePath {
				continue
			}
			e.To = c.ID
			stats.Resolved++
			return
		}
		dir := filepath.ToSlash(filepath.Dir(c.FilePath))
		crossRepo := callerRepo != "" && c.PkgName != "" && c.PkgName != callerRepo
		var matches bool
		if crossRepo {
			matches = dirMatchesImport(dir, importPath)
		} else {
			matches = strings.HasSuffix(dir, "/"+lastPathComponent(importPath)) ||
				dir == importPath || strings.HasSuffix(dir, importPath)
		}
		if matches {
			e.To = c.ID
			if crossRepo {
				e.CrossRepo = true
			}
			stats.Resolved++
			return
		}
	}

	if stdlib.IsStdLib(callerLang, importPath) {
		tn := basetypes.MakeToNodeBASE(callerLang, symbol, importPath)
		e.To = tn.ToString()
	} else {
		e.To = basetypes.ToNode{
			NodeKind:   basetypes.KindFunction,
			Name:       symbol,
			PkgName:    importPath,
			Source:     basetypes.SourceExt,
			Language:   callerLang,
			IsResolved: true,
		}.ToString()
	}
	stats.External++
}

// resolveImportAliasFromGraph 利用 EdgeImports 图将别名映射到文件路径。
func resolveImportAliasFromGraph(g graph_store.Store, ctx *ResolveContext, fromID, alias string) string {
	if alias == "" {
		return ""
	}
	normalizedAlias := strings.TrimPrefix(alias, "./")
	normalizedAlias = strings.TrimPrefix(normalizedAlias, "../")

	seen := map[string]bool{}
	queue := []string{fromID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if seen[curr] {
			continue
		}
		seen[curr] = true

		node := ctx.getNode(g, curr)
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindFile {
			for _, ie := range g.GetOutEdges(curr) {
				if ie.Kind != basetypes.EdgeImports {
					continue
				}
				if ie.Alias == normalizedAlias || ie.Alias == alias {
					target := g.GetNode(ie.To)
					if target != nil && target.Kind == basetypes.KindFile {
						return target.FilePath
					}
				}
			}
			return ""
		}
		if node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod {
			for fn := range g.NodesByKind(basetypes.KindFile) {
				if fn != nil && fn.FilePath == node.FilePath {
					queue = append(queue, fn.ID)
					break
				}
			}
		}
	}
	return ""
}

// resolveRelativeImportMember 解析相对导入路径的命名空间成员调用。
func resolveRelativeImportMember(g graph_store.Store, ctx *ResolveContext, e *basetypes.Edge, importPath, symbol string, stats *core.ResolveStats) bool {
	if !strings.HasPrefix(importPath, "./") && !strings.HasPrefix(importPath, "../") {
		return false
	}
	callerFilePath := ""
	if callerNode := g.GetNode(e.From); callerNode != nil {
		callerFilePath = callerNode.FilePath
	}
	if callerFilePath == "" {
		return false
	}

	callerDir := filepath.ToSlash(filepath.Dir(callerFilePath))
	resolvedModulePath := core.PathMatcher{}.ResolveRelativePath(callerDir, importPath)
	targetFile := core.FindImportTargetNode(
		func(id string) *basetypes.Node { return ctx.getNode(g, id) },
		resolvedModulePath,
	)
	if targetFile == nil {
		return false
	}

	kinds := []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindMethod}
	for _, c := range ctx.findNodesByName(g, symbol) {
		if c == nil {
			continue
		}
		if c.FilePath != targetFile.FilePath {
			continue
		}
		for _, k := range kinds {
			if c.Kind == k {
				e.To = c.ID
				e.Confidence = 1.0
				e.ConfidenceLabel = "EXTRACTED"
				stats.Resolved++
				return true
			}
		}
	}
	return false
}
