package query

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/others/dataflow"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

type summaryCollector struct {
	ctx    context.Context
	err    error
	filter toolscontract.ScopeFilter
	budget queryBudget
	stats  queryStats
	result toolscontract.FileSummaryResult
}

// GetFileSummary 返回指定文件的符号、导入、调用和数据流概要。
//
// 入参：
//   - req：文件路径、各摘要分区的结果上限和共享扫描预算。
//
// 返回值：
//   - toolscontract.FileSummaryResult：文件级子图摘要、扫描量和截断状态。
//   - error：文件路径为空时返回 toolscontract.ErrEmptyQuery。
func (s *Service) GetFileSummary(ctx context.Context, req toolscontract.FileSummaryRequest) (toolscontract.FileSummaryResult, error) {
	if req.FilePath == "" {
		return toolscontract.FileSummaryResult{}, toolscontract.ErrEmptyQuery
	}
	collector := summaryCollector{
		ctx:    ctx,
		filter: requestScopeFilter(req.WorkspaceID, req.RepositoryID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language),
		budget: normalizeBudget(req.Limit, 0, req.ScanBudget),
		result: toolscontract.FileSummaryResult{FilePath: req.FilePath, KindCounts: make(map[string]int)},
	}
	nodes, graphEdges, err := fileSummaryGraph(ctx, s.store, req.FilePath)
	if err != nil {
		return toolscontract.FileSummaryResult{}, err
	}
	nodes = filterNodesByScope(nodes, collector.filter)
	graphEdges, err = filterEdgesByScope(ctx, s.store, graphEdges, collector.filter)
	if err != nil {
		return toolscontract.FileSummaryResult{}, err
	}
	nodeIDs, fileIDs := collector.collectNodes(nodes)
	if graphEdges != nil {
		collector.collectEdges(graphEdges, nodeIDs, boolSet(fileIDs))
	} else {
		collector.collectFallbackEdges(s, req.FilePath, nodeIDs, fileIDs)
	}
	if collector.err != nil {
		return toolscontract.FileSummaryResult{}, collector.err
	}
	collector.finish()
	return collector.result, nil
}

func (c *summaryCollector) collectNodes(nodes []*basetypes.Node) (map[string]bool, []string) {
	sortNodes(nodes)
	nodeIDs := make(map[string]bool, len(nodes))
	fileIDs := make([]string, 0, 1)
	for _, node := range nodes {
		if node == nil {
			continue
		}
		c.stats.scannedNodes++
		nodeIDs[node.ID] = true
		c.result.KindCounts[string(node.Kind)]++
		if node.Kind == basetypes.KindFile && c.result.FileNode == nil {
			info := nodeInfo(node)
			c.result.FileNode = &info
			fileIDs = append(fileIDs, node.ID)
			continue
		}
		if len(c.result.Symbols) < c.budget.limit {
			c.result.Symbols = append(c.result.Symbols, nodeInfo(node))
		} else {
			c.stats.truncate(truncationLimit)
		}
	}
	return nodeIDs, fileIDs
}

func (c *summaryCollector) collectEdges(edges []*basetypes.Edge, nodeIDs, fileIDs map[string]bool) {
	sorted := append([]*basetypes.Edge(nil), edges...)
	sort.SliceStable(sorted, func(i, j int) bool { return callEdgeKey(sorted[i]) < callEdgeKey(sorted[j]) })
	for _, edge := range sorted {
		if !c.scanEdge() {
			return
		}
		c.classifyEdge(edge, nodeIDs, fileIDs)
	}
}

func (c *summaryCollector) classifyEdge(edge *basetypes.Edge, nodeIDs, fileIDs map[string]bool) {
	if edge == nil {
		return
	}
	switch {
	case fileIDs[edge.From] && edge.Kind == basetypes.EdgeImports:
		c.appendEdge(&c.result.Imports, edge)
	case nodeIDs[edge.From] && edge.Kind == basetypes.EdgeCalls:
		c.appendEdge(&c.result.Calls, edge)
	case nodeIDs[edge.From] && dataflow.IsDataflowKind(edge.Kind):
		c.appendEdge(&c.result.DataFlows, edge)
	}
}

func (c *summaryCollector) appendEdge(target *[]toolscontract.EdgeInfo, edge *basetypes.Edge) {
	if len(*target) >= c.budget.limit {
		c.stats.truncate(truncationLimit)
		return
	}
	*target = append(*target, edgeInfo(edge))
}

func (c *summaryCollector) collectFallbackEdges(
	service *Service,
	filePath string,
	nodeIDs map[string]bool,
	fileIDs []string,
) {
	ids := sortedSetKeys(nodeIDs)
	if len(fileIDs) == 0 {
		fileIDs = []string{filePath}
	}
	seenSources := make(map[string]bool, len(ids)+len(fileIDs))
	for _, id := range append(append([]string(nil), fileIDs...), ids...) {
		if seenSources[id] {
			continue
		}
		seenSources[id] = true
		edges, err := readOutEdges(c.ctx, service.store, id)
		if err != nil {
			c.err = err
			return
		}
		edges, err = filterEdgesByScope(c.ctx, service.store, edges, c.filter)
		if err != nil {
			c.err = err
			return
		}
		c.collectEdges(edges, nodeIDs, boolSet(fileIDs))
		if c.stats.truncationReason == truncationScanBudget {
			return
		}
	}
}

func (c *summaryCollector) scanEdge() bool {
	if c.stats.scannedEdges >= c.budget.scanBudget {
		c.stats.truncate(truncationScanBudget)
		return false
	}
	c.stats.scannedEdges++
	return true
}

func (c *summaryCollector) finish() {
	if len(c.result.KindCounts) == 0 {
		c.result.KindCounts = nil
	}
	sortEdges(c.result.Imports)
	sortEdges(c.result.Calls)
	sortEdges(c.result.DataFlows)
	c.result.ScannedNodes = c.stats.scannedNodes
	c.result.ScannedEdges = c.stats.scannedEdges
	c.result.Truncated = c.stats.truncated
	c.result.TruncationReason = c.stats.truncationReason
}

func fileSummaryGraph(ctx context.Context, store graph_store.ContextReader, filePath string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if reader, ok := store.(graph_store.ContextFileSubGraphReader); ok {
		return reader.GetFileSubGraphContext(ctx, filePath)
	}
	nodes, err := readFileNodes(ctx, store, filePath)
	return nodes, nil, err
}

func boolSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}

func sortedSetKeys(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func sortEdges(edges []toolscontract.EdgeInfo) {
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
