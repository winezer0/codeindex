package indexer3

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/pkg/projectdetect"
	"github.com/winezer0/parser/basetypes"
)

// applyRepoPrefix 为 ExtractionResult 中的所有节点设置RepoPrefix， 并补充 QualName。
func (idx *Indexer3) applyRepoPrefix(nodes []*basetypes.Node, edges []*basetypes.Edge) {
	if idx.repoPrefix == "" {
		return
	}
	prefix := idx.repoPrefix + "/"

	// 重写节点 ID 和文件路径，设置 PkgName 和 QualName
	for _, n := range nodes {
		if !strings.HasPrefix(n.ID, prefix) {
			n.ID = prefix + n.ID
		}
		if n.FilePath != "" && !strings.HasPrefix(n.FilePath, prefix) {
			n.FilePath = prefix + n.FilePath
		}
		// 设置仓库前缀（多仓库隔离标识）
		if idx.repoPrefix != "" {
			n.RepoPrefix = idx.repoPrefix
		}

		// 更新 workspace_id 元数据
		if idx.workspaceID != "" {
			n.WorkspaceID = idx.workspaceID
		}

		// 自动推导 ProjectID：从文件路径向上查找项目配置文件。
		// 若节点已有 ProjectID（由外部注入）则保留。
		if n.ProjectID == "" {
			n.ProjectID = projectdetect.DetectProjectID(n.FilePath)
		}

		// TODO 后面的不知道还需要吗
		// 填充 PkgName（提取器未设置时用 indexer 配置）
		if n.PkgName == "" {
			n.PkgName = idx.repoPrefix
		}
		// 填充 TypeName（从 Meta[basetypes.MetaReceiver] 提取，兼容直接构造的节点）
		if n.TypeName == "" && n.Meta != nil {
			if recv, ok := n.Meta[basetypes.MetaReceiver].(string); ok {
				n.TypeName = recv
			}
		}
		// 填充 QualName（无论是否已设置，都用目录前缀保证唯一性）
		if n.PkgName != "" {
			dir := path.Dir(n.FilePath)
			if dir == "." {
				dir = ""
			}
			dir = strings.ReplaceAll(dir, "/", ".")
			if n.TypeName != "" {
				n.QualName = dir + "/" + n.PkgName + "." + n.TypeName + "." + n.Name
			} else {
				n.QualName = dir + "/" + n.PkgName + "." + n.Name
			}
		}
	}

	// 重写边的端点 ID 和文件路径
	for _, e := range edges {
		if !strings.HasPrefix(e.From, prefix) {
			e.From = prefix + e.From
		}
		if !strings.HasPrefix(e.To, prefix) && !basetypes.IsUnresolvedTarget(e.To) && !basetypes.IsExternalSource(e.Source) {
			e.To = prefix + e.To
		}
		if e.SourceFile != "" && !strings.HasPrefix(e.SourceFile, prefix) {
			e.SourceFile = prefix + e.SourceFile
		}
	}
}
