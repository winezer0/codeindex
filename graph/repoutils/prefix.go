package repoutils

import (
	"path/filepath"
	"strings"
)

// PrefixPath 为文件路径添加仓库前缀（仅在多仓库模式下）。
// 用于将相对路径转换为图存储中使用的路径键。
// repoPrefix 为空时直接返回 relPath（单仓库模式）。
func PrefixPath(relPath, repoPrefix string) string {
	if repoPrefix == "" {
		return relPath
	}
	prefix := repoPrefix + "/"
	if strings.HasPrefix(relPath, prefix) {
		return relPath
	}
	return prefix + relPath
}

// StripPrefix 从带前缀的路径中去除仓库前缀，返回纯相对路径。
// 如果路径没有前缀（单仓库模式），直接返回原路径。
func StripPrefix(prefixedPath, repoPrefix string) string {
	if repoPrefix == "" {
		return prefixedPath
	}
	prefix := repoPrefix + "/"
	return strings.TrimPrefix(prefixedPath, prefix)
}

// RelKey 将绝对文件路径转换为相对于 absRoot 的键值。
// 返回的键使用正斜杠分隔符，在多仓库模式下会追加仓库前缀。
// 该键用于文件时间戳映射和 Trigram 搜索器的路径索引。
func RelKey(absPath, absRoot, repoPrefix string) string {
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		rel = absPath
	}
	rel = filepath.ToSlash(rel)
	if repoPrefix != "" {
		return repoPrefix + "/" + rel
	}
	return rel
}
