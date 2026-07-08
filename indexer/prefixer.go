package indexer

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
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
		if e.SourceFile != "" && !strings.HasPrefix(e.SourceFile, prefix) {
			e.SourceFile = prefix + e.SourceFile
		}
	}
}
