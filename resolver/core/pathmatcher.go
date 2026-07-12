// Package core 提供 resolver 包的路径匹配和导入解析工具。
package core

import (
	"github.com/winezer0/parser/basetypes"
)

// PathMatcher 提供路径匹配工具函数。
// 封装了目录匹配、相对路径解析等常用操作。
type PathMatcher struct{}

// DirMatchesImport 检查目录路径是否匹配导入路径。
// 支持精确匹配和后缀匹配（如 "app/helpers" 匹配 "some/app/helpers"）。
func (PathMatcher) DirMatchesImport(dir, importPath string) bool {
	return DirMatchesImport(dir, importPath)
}

// LastPathComponent 返回路径的最后一段。
func (PathMatcher) LastPathComponent(path string) string {
	return lastPathComponent(path)
}

// ResolveRelativePath 将相对路径解析为基于调用方目录的绝对路径。
func (PathMatcher) ResolveRelativePath(callerDir, relativePath string) string {
	return ResolveRelativePath(callerDir, relativePath)
}

// ModulePathToFilePath 将模块路径转换为可能的文件路径列表。
// 支持多种扩展名和 index 文件。
func (PathMatcher) ModulePathToFilePath(modulePath string) []string {
	return ModulePathToFilePath(modulePath)
}

// FindImportTargetNode 根据解析后的模块路径查找目标文件节点。
func FindImportTargetNode(getNode func(string) *basetypes.Node, modulePath string) *basetypes.Node {
	return FindImportTargetFile(getNode, modulePath)
}
