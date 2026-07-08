package lspprovider

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/semantic/enrich"
)

// claimByLineAndName 在图重写匹配的一条存根出边，升级目标为真实节点。
// 需 caller、边类型、源行号和尾部名称均匹配；多匹配判定为歧义不认领。
func claimByLineAndName(g graph_store.Store, fromID string, kind basetypes.EdgeKind, newTargetID string, line int) *basetypes.Edge {
	return enrich.ClaimBestStubCandidate(g, enrich.ClaimSpec{
		FromID:      fromID,
		Kind:        kind,
		NewTargetID: newTargetID,
		Line:        line,
	})
}

// claimByExactName 在图重写匹配的一条存根出边，升级目标为真实节点。
// 只需 caller、边类型和尾部名称匹配；多匹配判定为歧义不认领。
func claimByExactName(g graph_store.Store, fromID string, kind basetypes.EdgeKind, newTargetID string) *basetypes.Edge {
	return enrich.ClaimBestStubCandidate(g, enrich.ClaimSpec{
		FromID:      fromID,
		Kind:        kind,
		NewTargetID: newTargetID,
	})
}

// isEnrichableNode 判断节点是否属于 Enrich 主流程会处理的符号节点。
// 排除 file 和 import 类型，其余全部为可增强节点。
func isEnrichableNode(n *basetypes.Node) bool {
	if n == nil {
		return false
	}
	return n.Kind != basetypes.KindFile && n.Kind != basetypes.KindImport
}

// collectFileTargets 按文件聚合可增强节点，供 hover 阶段按文件生命周期并发处理。
func collectFileTargets(nodes []*basetypes.Node) []*fileTargets {
	fileList := make([]*fileTargets, 0)
	fileIndex := make(map[string]*fileTargets)
	for _, n := range nodes {
		if n == nil {
			continue
		}
		ft := fileIndex[n.FilePath]
		if ft == nil {
			ft = &fileTargets{rel: n.FilePath}
			fileIndex[n.FilePath] = ft
			fileList = append(fileList, ft)
		}
		ft.nodes = append(ft.nodes, n)
	}
	return fileList
}

// fileTargets 按文件分组的增强节点集合。
type fileTargets struct {
	rel   string
	nodes []*basetypes.Node
}

// enrichTarget 存储引用确认阶段的目标信息。
type enrichTarget struct {
	node *basetypes.Node
	edge *basetypes.Edge
}
