// Package core 提供 resolver 包共享的候选人查找和过滤工具。
package core

import (
	"path/filepath"

	"github.com/winezer0/parser/basetypes"
)

// CandidateFilter 定义候选人节点的过滤条件。
type CandidateFilter struct {
	// Kinds 允许的节点类型集合（空表示允许所有类型）
	Kinds map[basetypes.NodeKind]struct{}
	// FilePath 文件路径精确过滤（空表示不过滤）
	FilePath string
	// DirPrefix 文件路径目录前缀过滤（空表示不过滤）
	DirPrefix string
	// PkgName 包名过滤（空表示不过滤）
	PkgName string
	// Language 语言过滤（空表示不过滤）
	Language string
	// Predicate 自定义过滤函数（nil 表示不过滤）
	Predicate func(n *basetypes.Node) bool
}

// MatchKinds 创建仅过滤节点类型的 CandidateFilter。
func MatchKinds(kinds ...basetypes.NodeKind) CandidateFilter {
	m := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		m[k] = struct{}{}
	}
	return CandidateFilter{Kinds: m}
}

// MatchKindsInFile 创建过滤节点类型和文件路径的 CandidateFilter。
func MatchKindsInFile(filePath string, kinds ...basetypes.NodeKind) CandidateFilter {
	m := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		m[k] = struct{}{}
	}
	return CandidateFilter{Kinds: m, FilePath: filePath}
}

// MatchKindsInDir 创建过滤节点类型和目录路径的 CandidateFilter。
func MatchKindsInDir(dir string, kinds ...basetypes.NodeKind) CandidateFilter {
	m := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		m[k] = struct{}{}
	}
	return CandidateFilter{Kinds: m, DirPrefix: dir}
}

// CandidateNodes 从候选人切片中按条件过滤节点。
func CandidateNodes(candidates []*basetypes.Node, filter CandidateFilter) []*basetypes.Node {
	if len(candidates) == 0 {
		return nil
	}
	var out []*basetypes.Node
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if !matchFilter(c, filter) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// FirstCandidate 返回第一个匹配的候选人节点，无匹配返回 nil。
func FirstCandidate(candidates []*basetypes.Node, filter CandidateFilter) *basetypes.Node {
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if matchFilter(c, filter) {
			return c
		}
	}
	return nil
}

// matchFilter 检查节点是否满足过滤条件。
func matchFilter(n *basetypes.Node, filter CandidateFilter) bool {
	if len(filter.Kinds) > 0 {
		if _, ok := filter.Kinds[n.Kind]; !ok {
			return false
		}
	}
	if filter.FilePath != "" && n.FilePath != filter.FilePath {
		return false
	}
	if filter.DirPrefix != "" && filepath.Dir(n.FilePath) != filter.DirPrefix {
		return false
	}
	if filter.PkgName != "" && n.PkgName != filter.PkgName {
		return false
	}
	if filter.Language != "" && n.Language != filter.Language {
		return false
	}
	if filter.Predicate != nil && !filter.Predicate(n) {
		return false
	}
	return true
}
