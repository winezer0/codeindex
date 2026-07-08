package graph_memory

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// ExtractCandidates 候选节点提取（内存参考实现），对应 ExtractCandidatesScanner 存储接口
// 遍历所有函数、方法类型节点，在内存中执行多维度阈值过滤
// 统计指定边类型范围内：唯一上游调用方数量、唯一下游被调用方数量，最终输出符合条件的候选节点行数据
func (g *Graph) ExtractCandidates(
	kinds []basetypes.EdgeKind,
	minLines, minCallers, minFanOut int,
	pathPrefix string,
) []graph_store.ExtractCandidateRow {
	if len(kinds) == 0 {
		return nil
	}
	kset := make(map[basetypes.EdgeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	if len(kset) == 0 {
		return nil
	}
	var out []graph_store.ExtractCandidateRow
	for _, n := range g.NodesByKinds([]basetypes.NodeKind{basetypes.KindFunction, basetypes.KindMethod}) {
		if n == nil {
			continue
		}
		if pathPrefix != "" && !strings.HasPrefix(n.FilePath, pathPrefix) {
			continue
		}
		if n.StartLine == 0 || n.EndLine == 0 {
			continue
		}
		lineCount := n.EndLine - n.StartLine + 1
		if lineCount < minLines {
			continue
		}
		callerSet := make(map[string]struct{})
		for _, e := range g.GetInEdges(n.ID) {
			if e == nil {
				continue
			}
			if _, ok := kset[e.Kind]; !ok {
				continue
			}
			callerSet[e.From] = struct{}{}
		}
		if len(callerSet) < minCallers {
			continue
		}
		calleeSet := make(map[string]struct{})
		for _, e := range g.GetOutEdges(n.ID) {
			if e == nil {
				continue
			}
			if _, ok := kset[e.Kind]; !ok {
				continue
			}
			calleeSet[e.To] = struct{}{}
		}
		if len(calleeSet) < minFanOut {
			continue
		}
		out = append(out, graph_store.ExtractCandidateRow{
			NodeID:      n.ID,
			Name:        n.Name,
			FilePath:    n.FilePath,
			StartLine:   n.StartLine,
			EndLine:     n.EndLine,
			LineCount:   lineCount,
			CallerCount: len(callerSet),
			FanOut:      len(calleeSet),
		})
	}
	return out
}
