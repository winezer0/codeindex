package indexer

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// applyRepoPrefix 为 ExtractionResult 中所有节点 ID、边端点和文件路径添加仓库前缀。
// 在单仓库模式（repoPrefix 为空）下是一个无操作函数。
//
// 多仓库模式下，所有节点 ID 都以 "<prefix>/" 开头，这样不同仓库的同名符号
// 不会在共享图存储中发生 ID 冲突。
func (idx *Indexer) applyRepoPrefix(nodes []*basetypes.Node, edges []*basetypes.Edge) {
	if idx.repoPrefix == "" {
		return
	}
	prefix := idx.repoPrefix + "/"

	// 重写节点 ID 和文件路径
	for _, n := range nodes {
		if !strings.HasPrefix(n.ID, prefix) {
			n.ID = prefix + n.ID
		}
		if n.FilePath != "" && !strings.HasPrefix(n.FilePath, prefix) {
			n.FilePath = prefix + n.FilePath
		}
		// 更新 workspace_id 和 project_id 元数据
		if idx.workspaceID != "" {
			if n.Meta == nil {
				n.Meta = make(map[string]any)
			}
			n.Meta["workspace_id"] = idx.workspaceID
		}
		if idx.projectID != "" {
			if n.Meta == nil {
				n.Meta = make(map[string]any)
			}
			n.Meta["project_id"] = idx.projectID
		}
	}

	// 重写边的端点 ID 和文件路径
	for _, e := range edges {
		if !strings.HasPrefix(e.From, prefix) {
			e.From = prefix + e.From
		}
		if !strings.HasPrefix(e.To, prefix) && !strings.HasPrefix(e.To, "unresolved::") && !strings.HasPrefix(e.To, "external::") {
			e.To = prefix + e.To
		}
		if e.FilePath != "" && !strings.HasPrefix(e.FilePath, prefix) {
			e.FilePath = prefix + e.FilePath
		}
	}
}

// relKey 将绝对文件路径转换为相对于 absRoot 的键值。
// 返回的键使用正斜杠分隔符，在多仓库模式下会追加仓库前缀。
// 该键用于 fileMtimes 映射，也用于 Trigram 搜索器的路径索引。
func (idx *Indexer) relKey(absPath, absRoot string) string {
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		rel = absPath
	}
	rel = filepath.ToSlash(rel)
	if idx.repoPrefix != "" {
		return idx.repoPrefix + "/" + rel
	}
	return rel
}

// prefixPath 为文件路径添加仓库前缀（仅在多仓库模式下）。
// 用于将相对路径转换为图存储中使用的路径键。
func (idx *Indexer) prefixPath(relPath string) string {
	if idx.repoPrefix == "" {
		return relPath
	}
	if strings.HasPrefix(relPath, idx.repoPrefix+"/") {
		return relPath
	}
	return idx.repoPrefix + "/" + relPath
}

// stripPrefix 从带前缀的路径中去除仓库前缀，返回纯相对路径。
// 如果路径没有前缀（单仓库模式），直接返回原路径。
func (idx *Indexer) stripPrefix(prefixedPath string) string {
	if idx.repoPrefix == "" {
		return prefixedPath
	}
	prefix := idx.repoPrefix + "/"
	return strings.TrimPrefix(prefixedPath, prefix)
}
