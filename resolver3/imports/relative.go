package imports

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/modules"
	"github.com/winezer0/parser/basetypes"
)

// pkgIndex 全局包名索引，由 indexer3 在 Phase 0 构建并注入。
var pkgIndex *modules.PackageIndex

// SetPackageIndex 注入全局包名索引供 import 解析使用。
func SetPackageIndex(idx *modules.PackageIndex) {
	pkgIndex = idx
}

// ResolveRelativeImports resolves relative import paths (./foo, ../bar) to file nodes.
// Multi-repo compatible: iterates all edges (not just repo-scoped).
func ResolveRelativeImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::") {
			continue
		}
		relPath := strings.TrimPrefix(to, "import::")
		if !strings.HasPrefix(relPath, "./") && !strings.HasPrefix(relPath, "../") {
			continue
		}
		caller := g.GetNode(e.From)
		if caller == nil || caller.FilePath == "" {
			continue
		}
		dir := filepath.Dir(caller.FilePath)
		resolvedPath := filepath.ToSlash(filepath.Join(dir, relPath))
		if n := findFileNodeInGraph(g, resolvedPath); n != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = n.ID
			e.Confidence = 0.95
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}

// ResolveNPMImports resolves npm package imports to module nodes.
func ResolveNPMImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::") {
			continue
		}
		pkgPath := strings.TrimPrefix(to, "import::")
		if strings.HasPrefix(pkgPath, ".") || strings.HasPrefix(pkgPath, "/") {
			continue
		}
		moduleID := "module::" + pkgPath
		if g.GetNode(moduleID) != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = moduleID
			e.Confidence = 0.9
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}

// ResolveWorkspaceImports resolves workspace: protocol imports (Rust).
func ResolveWorkspaceImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::workspace:") {
			continue
		}
		name := strings.TrimPrefix(to, "import::workspace:")
		for n := range g.NodesByKind(basetypes.KindModule) {
			if n != nil && n.Name == name {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
				e.To = n.ID
				e.Confidence = 0.9
				e.Origin = basetypes.OriginASTResolved
				resolved++
				break
			}
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}

// ResolveProjectInternalImports 使用全局包名索引解析项目内部的 import 路径。
// 在 Go 项目中，import "example.com/myapp/internal/auth" 需要匹配到 internal/auth 目录。
func ResolveProjectInternalImports(g graph_store.Store) int {
	if g == nil || pkgIndex == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::") {
			continue
		}
		importPath := strings.TrimPrefix(to, "import::")
		if strings.HasPrefix(importPath, ".") || strings.HasPrefix(importPath, "/") {
			continue
		}
		// 使用包名索引解析
		callerNode := g.GetNode(e.From)
		callerDir := ""
		if callerNode != nil && callerNode.FilePath != "" {
			callerDir = filepath.Dir(callerNode.FilePath)
		}
		if dir, ok := pkgIndex.Resolve(callerDir, importPath); ok {
			// 找到目录后，定位该目录下的文件节点
			if n := findFileInDir(g, dir); n != nil {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
				e.To = n.ID
				e.Confidence = 0.85
				e.Origin = basetypes.OriginASTResolved
				resolved++
			}
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}
func ResolveGoModuleImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	resolved := 0
	var batch []graph_store.EdgeReindex
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		to := e.To
		if !strings.HasPrefix(to, "import::") {
			continue
		}
		importPath := strings.TrimPrefix(to, "import::")
		if strings.HasPrefix(importPath, ".") || strings.HasPrefix(importPath, "/") {
			continue
		}
		if mod := findModuleByPath(g, importPath); mod != nil {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: e.To})
			e.To = mod.ID
			e.Confidence = 0.85
			e.Origin = basetypes.OriginASTResolved
			resolved++
		}
	}
	if len(batch) > 0 {
		g.ReindexEdges(batch)
	}
	return resolved
}

// findFileNodeInGraph finds a file node by its path or ID.
func findFileNodeInGraph(g graph_store.Store, filePath string) *basetypes.Node {
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n != nil && (n.FilePath == filePath || n.ID == filePath) {
			return n
		}
	}
	return nil
}

// findFileInDir finds the first file node within the given directory.
func findFileInDir(g graph_store.Store, dir string) *basetypes.Node {
	if dir == "." || dir == "" {
		// 根目录：返回第一个 main package 文件
		for n := range g.NodesByKind(basetypes.KindFile) {
			if n != nil && n.FilePath != "" && !strings.Contains(n.FilePath, "/") {
				return n
			}
		}
	}
	prefix := dir + "/"
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n != nil && n.FilePath != "" {
			if n.FilePath == dir || strings.HasPrefix(n.FilePath, prefix) {
				return n
			}
		}
	}
	return nil
}
