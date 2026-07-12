package resolver

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/stdlib"
	"github.com/winezer0/parser/basetypes"
)

// resolveExtern handles "extern::<importPath>::<symbol>" targets produced
// by the parser when a selector call's receiver matches an import alias.
//
// Resolution order:
//  1. Look for <symbol> defined in a file whose dir matches the import
//     path — this catches cross-repo calls into another indexed tree
//     (e.g. service A calls service B's exported function).
//  2. Otherwise, keep the package-qualified target so the UI can render
//     "crosses web → encoding/json" instead of a bare em-dash. The
//     prefix chosen encodes whether the path looks stdlib-like (no dot
//     in first segment, for Go) vs a module path (dotted or vendored).
//
// Nothing is created as a graph node — these are bookkeeping strings,
// same as the existing "ext::<path>" stubs for unresolved imports.
func (r *Resolver) resolveExtern(e *basetypes.Edge, spec string, stats *ResolveStats) {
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

	// Pass 0: 处理相对导入路径的命名空间成员调用（如 helpers.lookup()，其中 helpers 来自 import * as helpers from './helpers'）
	// 将相对路径解析为绝对模块路径，查找目标文件节点，再查找导出的函数节点。
	if r.resolveRelativeImportMember(e, importPath, symbol, stats) {
		return
	}

	// Derive the caller's language for correct stdlib detection.
	callerLang := ""
	if callerNode := r.graph.GetNode(e.From); callerNode != nil {
		callerLang = callerNode.Language
	}

	// Pass 1: use the import graph (EdgeImports) to resolve the import
	// alias to an actual file scope. This handles namespace imports like
	// `import * as helpers from './helpers'` where the import alias needs
	// to be mapped to the resolved file node via EdgeImports edges.
	importedFilePath := r.resolveImportAliasFromGraph(e.From, importPath)

	callerRepo := r.callerPkgName(e)
	candidates := r.cachedFindNodesByName(symbol)
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod && c.Kind != basetypes.KindType && c.Kind != basetypes.KindInterface {
			continue
		}
		// If we resolved the import to a specific file, restrict the
		// search to that file's scope.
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
			matches = strings.HasSuffix(dir, "/"+lastPathComponent(importPath)) || dir == importPath || strings.HasSuffix(dir, importPath)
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

// resolveImportAliasFromGraph 利用已解析的 EdgeImports 图将导入别名映射到实际文件路径。
// 例如 `import * as helpers from './helpers'` 中，alias="helpers"，
// 对应的 EdgeImports 边的 To 指向 `app/helpers/index.ts` 文件节点。
func (r *Resolver) resolveImportAliasFromGraph(fromID string, alias string) string {
	if alias == "" {
		return ""
	}
	// 标准化别名：去除相对路径前缀 `./` 和 `../`，因为 EdgeImports.Alias
	// 保存的是本地别名（如 "helpers"），而 spec 中的 importPath 可能
	// 包含源码路径前缀（如 "./helpers"）。
	normalizedAlias := strings.TrimPrefix(alias, "./")
	normalizedAlias = strings.TrimPrefix(normalizedAlias, "../")

	// 从调用方节点向上查找到文件节点。
	seen := map[string]bool{}
	queue := []string{fromID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if seen[curr] {
			continue
		}
		seen[curr] = true

		node := r.graph.GetNode(curr)
		if node == nil {
			continue
		}
		// 找到文件节点：检查其 EdgeImports 出边
		if node.Kind == basetypes.KindFile {
			for _, ie := range r.graph.GetOutEdges(curr) {
				if ie.Kind != basetypes.EdgeImports {
					continue
				}
				if ie.Alias == normalizedAlias || ie.Alias == alias {
					target := r.graph.GetNode(ie.To)
					if target != nil && target.Kind == basetypes.KindFile {
						return target.FilePath
					}
				}
			}
			return ""
		}
		// 对于函数/方法节点，通过 FilePath 找到其定义的文件节点
		if node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod {
			// 函数节点的 FilePath 就是其定义的文件路径
			// 文件节点的 ID 是统一格式，需要遍历查找
			for fn := range r.graph.NodesByKind(basetypes.KindFile) {
				if fn != nil && fn.FilePath == node.FilePath {
					queue = append(queue, fn.ID)
					break
				}
			}
		}
	}
	return ""
}

// resolveImport resolves import edges to package, file, or dependency targets.
func (r *Resolver) resolveImport(e *basetypes.Edge, importPath string, stats *ResolveStats) {
	callerRepo := r.callerPkgName(e)

	importPath, npmAliased := rewriteNpmAliasImport(r.npmAlias, e.SourceFile, importPath)

	node := r.cachedGetNodeByQualName(importPath)
	if node != nil {
		e.To = node.ID
		if callerRepo != "" && node.PkgName != "" && node.PkgName != callerRepo {
			e.CrossRepo = true
		}
		stats.Resolved++
		return
	}

	collectAll := r.workspaceMembers != nil
	var sameRepo, crossRepoNode *basetypes.Node
	var sameRepoAll []*basetypes.Node
	consider := func(n *basetypes.Node) {
		if n.Kind != basetypes.KindFile {
			return
		}
		if callerRepo == "" || n.PkgName == callerRepo {
			if sameRepo == nil {
				sameRepo = n
			}
			if collectAll {
				sameRepoAll = append(sameRepoAll, n)
			}
			return
		}
		if crossRepoNode == nil && dirMatchesImport(filepath.ToSlash(filepath.Dir(n.FilePath)), importPath) {
			crossRepoNode = n
		}
	}
	stop := func() bool { return sameRepo != nil && !collectAll }
	if r.dirIndex != nil {
		for _, n := range r.dirIndex[importPath] {
			consider(n)
			if stop() {
				break
			}
		}
		if sameRepo == nil || collectAll {
			for _, n := range r.lastDirIndex[lastPathComponent(importPath)] {
				consider(n)
				if stop() {
					break
				}
			}
		}
	} else {
		for n := range r.graph.NodesByKind(basetypes.KindFile) {
			dir := filepath.ToSlash(filepath.Dir(n.FilePath))
			if strings.HasSuffix(dir, lastPathComponent(importPath)) || dir == importPath {
				consider(n)
				if stop() {
					break
				}
			}
		}
	}

	if sameRepo != nil {
		if ws := r.preferSameWorkspaceFile(e.SourceFile, sameRepoAll); ws != nil {
			sameRepo = ws
		}
		e.To = sameRepo.ID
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

	if depNode := r.lookupDepModule(callerRepo, importPath); depNode != nil {
		e.To = depNode.ID
		stats.Resolved++
		return
	}

	if npmAliased {
		if pkg := npmPackagePrefix(importPath); pkg != "" {
			if node := r.cachedGetNodeByQualName(pkg); node != nil {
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

// resolveTypeOrFunc resolves unresolved edges that could be either a type
// reference or a function reference.
func (r *Resolver) resolveTypeOrFunc(e *basetypes.Edge, name string, stats *ResolveStats) {
	callerRepo := r.callerPkgName(e)
	candidates := r.cachedFindNodesByNameInRepo(name, callerRepo)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerDir := filepath.ToSlash(filepath.Dir(e.SourceFile))

	for _, c := range candidates {
		if (c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface) && filepath.ToSlash(filepath.Dir(c.FilePath)) == callerDir {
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

// lookupDepModule returns the dep::<module> contract node whose
// module path is a prefix of importPath, scoped to the caller's repo.
func (r *Resolver) lookupDepModule(callerRepo, importPath string) *basetypes.Node {
	for _, entry := range r.depModuleIndex[callerRepo] {
		if importPath == entry.modulePath || strings.HasPrefix(importPath, entry.modulePath+"/") {
			return entry.node
		}
	}
	return nil
}

// resolveRelativeImportMember 解析相对导入路径的命名空间成员调用。
// 例如 helpers.lookup()，其中 helpers 来自 `import * as helpers from './helpers'`。
// 将相对路径解析为绝对模块路径，查找目标文件节点，再查找导出的函数节点。
func (r *Resolver) resolveRelativeImportMember(e *basetypes.Edge, importPath, symbol string, stats *ResolveStats) bool {
	// 只处理相对路径
	if !strings.HasPrefix(importPath, "./") && !strings.HasPrefix(importPath, "../") {
		return false
	}

	// 获取调用方文件路径
	callerFilePath := ""
	if callerNode := r.graph.GetNode(e.From); callerNode != nil {
		callerFilePath = callerNode.FilePath
	}
	if callerFilePath == "" {
		return false
	}

	// 将相对路径解析为绝对模块路径
	callerDir := filepath.ToSlash(filepath.Dir(callerFilePath))
	resolvedModulePath := filepath.ToSlash(filepath.Join(callerDir, importPath))

	// 查找目标文件节点
	targetFilePath := r.findImportTargetFile(resolvedModulePath)
	if targetFilePath == "" {
		return false
	}

	// 在该文件中查找导出的函数/方法节点
	candidates := r.cachedFindNodesByName(symbol)
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
			continue
		}
		if c.FilePath == targetFilePath {
			e.To = c.ID
			e.Confidence = 1.0
			e.ConfidenceLabel = "EXTRACTED"
			stats.Resolved++
			return true
		}
	}

	return false
}

// findImportTargetFile 根据解析后的模块路径查找目标文件节点路径。
// 支持多种扩展名（.ts, .tsx, .js, .jsx）和 index 文件。
func (r *Resolver) findImportTargetFile(resolvedModulePath string) string {
	// 收集所有文件节点进行匹配
	for n := range r.graph.NodesByKind(basetypes.KindFile) {
		if n == nil {
			continue
		}
		// 精确匹配
		if n.FilePath == resolvedModulePath {
			return n.FilePath
		}
		// 带扩展名匹配
		for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"} {
			if n.FilePath == resolvedModulePath+ext {
				return n.FilePath
			}
		}
		// index 文件匹配
		for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"} {
			if n.FilePath == resolvedModulePath+"/index"+ext {
				return n.FilePath
			}
		}
	}
	return ""
}
