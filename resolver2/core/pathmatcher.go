package core

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// PathMatcher 提供路径匹配和相对路径解析功能。
type PathMatcher struct{}

// ResolveRelativePath 将相对于 callerDir 的相对路径解析为绝对模块路径。
func (PathMatcher) ResolveRelativePath(callerDir, relPath string) string {
	var parts []string
	if callerDir != "" {
		parts = strings.Split(callerDir, "/")
	}
	for _, seg := range strings.Split(relPath, "/") {
		switch seg {
		case "", ".":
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

// DirMatchesImport 报告目录路径是否对应于 importPath。
// 目录必须是 importPath 的真实后缀，而非仅最后一段匹配。
func (PathMatcher) DirMatchesImport(dir, importPath string) bool {
	if dir == "" || importPath == "" {
		return false
	}
	return dir == importPath ||
		strings.HasSuffix(dir, "/"+importPath) ||
		strings.HasSuffix(dir, importPath)
}

// CandidateFilter 封装节点候选过滤条件。
type CandidateFilter struct {
	Kinds    []basetypes.NodeKind
	FilePath string
	Dir      string
}

// MatchKinds 按节点类型过滤。
func MatchKinds(kinds ...basetypes.NodeKind) CandidateFilter {
	return CandidateFilter{Kinds: kinds}
}

// MatchKindsInFile 按节点类型和文件路径过滤。
func MatchKindsInFile(filePath string, kinds ...basetypes.NodeKind) CandidateFilter {
	return CandidateFilter{Kinds: kinds, FilePath: filePath}
}

// MatchKindsInDir 按节点类型和目录过滤。
func MatchKindsInDir(dir string, kinds ...basetypes.NodeKind) CandidateFilter {
	return CandidateFilter{Kinds: kinds, Dir: dir}
}

// FirstCandidate 返回第一个满足过滤条件的候选节点。
func FirstCandidate(candidates []*basetypes.Node, filter CandidateFilter) *basetypes.Node {
	kindSet := make(map[basetypes.NodeKind]bool, len(filter.Kinds))
	for _, k := range filter.Kinds {
		kindSet[k] = true
	}
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if len(kindSet) > 0 && !kindSet[c.Kind] {
			continue
		}
		if filter.FilePath != "" && c.FilePath != filter.FilePath {
			continue
		}
		if filter.Dir != "" {
			nodeDir := filepath.ToSlash(filepath.Dir(c.FilePath))
			if nodeDir != filter.Dir && !strings.HasSuffix(nodeDir, "/"+filter.Dir) {
				continue
			}
		}
		return c
	}
	return nil
}

// FindImportTargetNode 查找导入路径对应的文件节点。
func FindImportTargetNode(getNode func(id string) *basetypes.Node, modulePath string) *basetypes.Node {
	if modulePath == "" {
		return nil
	}
	// 直接尝试作为节点 ID
	if n := getNode(modulePath); n != nil {
		return n
	}
	// 尝试加上常见扩展名
	for _, ext := range []string{"", "/index"} {
		cand := modulePath + ext
		if n := getNode(cand); n != nil {
			return n
		}
	}
	return nil
}
