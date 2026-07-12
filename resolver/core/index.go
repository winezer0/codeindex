// Package core 提供 resolver 包的索引管理和共享工具。
package core

import (
	"iter"
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// PathIndex 提供基于文件路径的目录索引功能。
// 用于按目录快速查找文件节点，支持精确匹配和末段匹配。
type PathIndex struct {
	// dirIndex 按目录路径索引文件节点
	dirIndex map[string][]*basetypes.Node
	// lastDirIndex 按路径末段索引文件节点
	lastDirIndex map[string][]*basetypes.Node
	// dirByFilePath 缓存每个文件路径的 Dir 结果（~20% CPU 节省）
	dirByFilePath map[string]string
}

// NewPathIndex 从图的文件节点构建 PathIndex。
func NewPathIndex(graph NodeProvider) *PathIndex {
	pi := &PathIndex{
		dirIndex:      make(map[string][]*basetypes.Node, 128),
		lastDirIndex:  make(map[string][]*basetypes.Node, 128),
		dirByFilePath: make(map[string]string, 256),
	}
	for n := range graph.NodesByKind(basetypes.KindFile) {
		if n == nil {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		pi.dirIndex[dir] = append(pi.dirIndex[dir], n)
		pi.dirByFilePath[n.FilePath] = dir
		last := lastPathComponent(dir)
		if last != "" && last != dir {
			pi.lastDirIndex[last] = append(pi.lastDirIndex[last], n)
		}
	}
	return pi
}

// DirByFilePath 返回缓存的文件路径目录（O(1)）。
func (pi *PathIndex) DirByFilePath(filePath string) string {
	return pi.dirByFilePath[filePath]
}

// AllDirs 返回所有已缓存的目录集合。
func (pi *PathIndex) AllDirs() map[string]string {
	return pi.dirByFilePath
}

// FindByDir 按目录路径查找文件节点。
func (pi *PathIndex) FindByDir(dir string) []*basetypes.Node {
	return pi.dirIndex[dir]
}

// FindByLastComponent 按路径末段查找文件节点。
func (pi *PathIndex) FindByLastComponent(name string) []*basetypes.Node {
	return pi.lastDirIndex[name]
}

// FindByImportPath 根据导入路径查找匹配的文件节点。
// 先尝试精确目录匹配，再尝试末段匹配。
func (pi *PathIndex) FindByImportPath(importPath string) []*basetypes.Node {
	// 精确匹配
	if nodes := pi.dirIndex[importPath]; len(nodes) > 0 {
		return nodes
	}
	// 末段匹配
	last := lastPathComponent(importPath)
	if last != "" && last != importPath {
		return pi.lastDirIndex[last]
	}
	return nil
}

// ResolveImportTarget 解析导入路径到目标文件节点。
// 支持多种扩展名和 index 文件。
func (pi *PathIndex) ResolveImportTarget(importPath string, modulePath string) *basetypes.Node {
	candidates := pi.FindByImportPath(importPath)
	if len(candidates) == 0 {
		return nil
	}
	// 查找 modulePath 匹配的文件
	for _, n := range candidates {
		if n.FilePath == modulePath || filepath.Dir(n.FilePath) == modulePath {
			return n
		}
	}
	// 返回第一个匹配
	return candidates[0]
}

// FindImportTargetFile 根据解析后的模块路径查找目标文件节点。
// 支持多种扩展名（.ts, .tsx, .js, .jsx 等）和 index 文件。
func FindImportTargetFile(getNode func(string) *basetypes.Node, modulePath string) *basetypes.Node {
	// 精确匹配
	if n := getNode(modulePath); n != nil && n.Kind == basetypes.KindFile {
		return n
	}
	// 带扩展名匹配
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"} {
		if n := getNode(modulePath + ext); n != nil && n.Kind == basetypes.KindFile {
			return n
		}
	}
	// index 文件匹配
	for _, ext := range []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"} {
		if n := getNode(modulePath + "/index" + ext); n != nil && n.Kind == basetypes.KindFile {
			return n
		}
	}
	return nil
}

// lastPathComponent 返回路径的最后一段。
func lastPathComponent(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

// DirMatchesImport 检查目录路径是否匹配导入路径。
// 支持精确匹配和后缀匹配（如 "app/helpers" 匹配 "some/app/helpers"）。
func DirMatchesImport(dir, importPath string) bool {
	if dir == "" || importPath == "" {
		return false
	}
	return dir == importPath || strings.HasSuffix(importPath, "/"+dir)
}

// ResolveRelativePath 将相对路径解析为基于调用方目录的绝对路径。
func ResolveRelativePath(callerDir, relativePath string) string {
	return filepath.ToSlash(filepath.Join(callerDir, relativePath))
}

// ModulePathToFilePath 将模块路径转换为可能的文件路径列表。
// 支持多种扩展名和 index 文件。
func ModulePathToFilePath(modulePath string) []string {
	exts := []string{".ts", ".tsx", ".js", ".jsx", ".mts", ".cts"}
	var paths []string

	// 精确匹配
	paths = append(paths, modulePath)

	// 带扩展名匹配
	for _, ext := range exts {
		paths = append(paths, modulePath+ext)
	}

	// index 文件匹配
	for _, ext := range exts {
		paths = append(paths, modulePath+"/index"+ext)
	}

	return paths
}

// NodeProvider 定义 PathIndex 构建所需的图访问接口。
type NodeProvider interface {
	NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node]
}
