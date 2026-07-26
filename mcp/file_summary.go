package mcp

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/parser/basetypes"
)

// GetFileSummary 返回指定文件的符号、导入、调用、数据流和敏感 API 概要。
//
// 入参：
//   - req：文件路径。
//
// 返回值：
//   - FileSummaryResult：文件级子图摘要。
//   - error：文件路径为空时返回 ErrEmptyQuery。
func (s *Service) GetFileSummary(req FileSummaryRequest) (FileSummaryResult, error) {
	if req.FilePath == "" {
		return FileSummaryResult{}, ErrEmptyQuery
	}
	nodes, graphEdges := fileSummaryGraph(s.store, req.FilePath)
	sortNodes(nodes)
	result := FileSummaryResult{
		FilePath:   req.FilePath,
		KindCounts: make(map[string]int),
	}
	nodeIDs := make(map[string]bool, len(nodes))
	fileIDs := make([]string, 0, 1)
	for _, n := range nodes {
		if n == nil {
			continue
		}
		nodeIDs[n.ID] = true
		result.KindCounts[string(n.Kind)]++
		if n.Kind == basetypes.KindFile && result.FileNode == nil {
			info := nodeInfo(n)
			result.FileNode = &info
			fileIDs = append(fileIDs, n.ID)
			continue
		}
		result.Symbols = append(result.Symbols, nodeInfo(n))
		if isSensitiveNode(n, sensitiveRules()) {
			result.SensitiveAPICount++
		}
	}
	if graphEdges != nil {
		fileIDSet := boolSet(fileIDs)
		result.Imports = selectGraphEdges(graphEdges, fileIDSet, basetypes.EdgeImports, 50, false)
		result.Calls = selectGraphEdges(graphEdges, nodeIDs, basetypes.EdgeCalls, 100, false)
		result.DataFlows = selectGraphEdges(graphEdges, nodeIDs, "", 100, true)
	} else {
		result.Imports = fileImportEdges(s, req.FilePath, fileIDs, 50)
		result.Calls = collectFileEdges(s, nodeIDs, basetypes.EdgeCalls, 100)
		result.DataFlows = collectDataflowEdges(s, nodeIDs, 100)
	}
	result.SensitiveAPICount += countSensitiveCallTargets(s, result.Calls)
	if len(result.KindCounts) == 0 {
		result.KindCounts = nil
	}
	sort.SliceStable(result.Symbols, func(i, j int) bool {
		return result.Symbols[i].ID < result.Symbols[j].ID
	})
	return result, nil
}

func fileSummaryGraph(store graph_store.Reader, filePath string) ([]*basetypes.Node, []*basetypes.Edge) {
	if reader, ok := store.(graph_store.FileSubGraphReader); ok {
		return reader.GetFileSubGraph(filePath)
	}
	return store.GetFileNodes(filePath), nil
}

func boolSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

func selectGraphEdges(
	edges []*basetypes.Edge,
	sources map[string]bool,
	kind basetypes.EdgeKind,
	limit int,
	dataflowOnly bool,
) []EdgeInfo {
	out := make([]EdgeInfo, 0, min(len(edges), limit))
	for _, edge := range edges {
		if edge == nil || !sources[edge.From] {
			continue
		}
		if dataflowOnly && !dataflow.IsDataflowKind(edge.Kind) {
			continue
		}
		if !dataflowOnly && edge.Kind != kind {
			continue
		}
		out = append(out, edgeInfo(edge))
		if len(out) >= limit {
			break
		}
	}
	sortEdges(out)
	return out
}

func fileImportEdges(s *Service, filePath string, fileIDs []string, limit int) []EdgeInfo {
	ids := append([]string(nil), fileIDs...)
	if len(ids) == 0 {
		ids = append(ids, filePath)
	}
	out := make([]EdgeInfo, 0, limit)
	for _, id := range ids {
		out = append(out, fileEdges(s.store.GetOutEdges(id), basetypes.EdgeImports, limit-len(out))...)
		if len(out) >= limit {
			break
		}
	}
	sortEdges(out)
	return out
}

func collectFileEdges(s *Service, nodeIDs map[string]bool, kind basetypes.EdgeKind, limit int) []EdgeInfo {
	out := make([]EdgeInfo, 0, limit)
	for id := range nodeIDs {
		for _, e := range s.store.GetOutEdges(id) {
			if e == nil || e.Kind != kind {
				continue
			}
			out = append(out, edgeInfo(e))
			if len(out) >= limit {
				return out
			}
		}
	}
	sortEdges(out)
	return out
}

func collectDataflowEdges(s *Service, nodeIDs map[string]bool, limit int) []EdgeInfo {
	out := make([]EdgeInfo, 0, limit)
	for id := range nodeIDs {
		for _, e := range s.store.GetOutEdges(id) {
			if e == nil || !dataflow.IsDataflowKind(e.Kind) {
				continue
			}
			out = append(out, edgeInfo(e))
			if len(out) >= limit {
				return out
			}
		}
	}
	sortEdges(out)
	return out
}

func fileEdges(edges []*basetypes.Edge, kind basetypes.EdgeKind, limit int) []EdgeInfo {
	out := make([]EdgeInfo, 0, min(len(edges), limit))
	for _, e := range edges {
		if e == nil || e.Kind != kind {
			continue
		}
		out = append(out, edgeInfo(e))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func sortEdges(edges []EdgeInfo) {
	sort.SliceStable(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		if edges[i].Kind != edges[j].Kind {
			return edges[i].Kind < edges[j].Kind
		}
		return edges[i].Line < edges[j].Line
	})
}

func countSensitiveCallTargets(s *Service, calls []EdgeInfo) int {
	count := 0
	rules := sensitiveRules()
	for _, call := range calls {
		if isSensitiveNode(s.store.GetNode(call.To), rules) {
			count++
		}
	}
	return count
}
