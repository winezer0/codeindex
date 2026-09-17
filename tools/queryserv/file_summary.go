package queryserv

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func callEdgeKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind)
}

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
		filter: requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language),
		budget: normalizeBudget(req.Limit, 0, req.ScanBudget),
		result: toolscontract.FileSummaryResult{FilePath: req.FilePath, KindCounts: make(map[string]int)},
	}
	nodes, graphEdges, err := fileSummaryGraph(ctx, s.store, req.FilePath)
	if err != nil {
		return toolscontract.FileSummaryResult{}, err
	}
	nodes = filterNodesByScope(nodes, collector.filter)
	if matchingFileScopeCount(nodes) > 1 {
		return toolscontract.FileSummaryResult{}, toolscontract.ErrAmbiguousScope
	}
	graphEdges, err = filterEdgesByScope(ctx, s.store, graphEdges, collector.filter)
	if err != nil {
		return toolscontract.FileSummaryResult{}, err
	}
	nodeIDs := collector.collectNodes(nodes)
	collector.collectEdges(graphEdges, nodeIDs)
	if err := collector.collectImports(s.store, req.FilePath, nodes); err != nil {
		return toolscontract.FileSummaryResult{}, err
	}
	if collector.err != nil {
		return toolscontract.FileSummaryResult{}, collector.err
	}
	collector.finish()
	return collector.result, nil
}
func (c *summaryCollector) collectNodes(nodes []*basetypes.Node) map[string]bool {
	sortNodes(nodes)
	nodeIDs := make(map[string]bool, len(nodes))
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
			continue
		}
		if len(c.result.Symbols) < c.budget.limit {
			c.result.Symbols = append(c.result.Symbols, nodeInfo(node))
		} else {
			c.stats.truncate(toolscontract.TruncationReasonLimit)
		}
	}
	return nodeIDs
}
func (c *summaryCollector) collectEdges(edges []*basetypes.Edge, nodeIDs map[string]bool) {
	sorted := append([]*basetypes.Edge(nil), edges...)
	sort.SliceStable(sorted, func(i, j int) bool { return callEdgeKey(sorted[i]) < callEdgeKey(sorted[j]) })
	for _, edge := range sorted {
		if !c.scanEdge() {
			return
		}
		c.classifyEdge(edge, nodeIDs)
	}
}
func (c *summaryCollector) classifyEdge(edge *basetypes.Edge, nodeIDs map[string]bool) {
	if edge == nil {
		return
	}
	switch {
	case nodeIDs[edge.From] && edge.Kind == basetypes.EdgeCalls:
		c.appendEdge(&c.result.Calls, edge)
	case nodeIDs[edge.From] && basetypes.IsDataFlowKind(edge.Kind):
		c.appendEdge(&c.result.DataFlows, edge)
	}
}
func (c *summaryCollector) collectImports(store graph_store.ContextReader, filePath string, nodes []*basetypes.Node) error {
	if c.result.FileNode == nil {
		return nil
	}
	reader, ok := store.(interface {
		ListImportBindingsInScopeContext(context.Context, scope.CodeScope, string) ([]graph_store.ImportBinding, error)
	})
	if !ok {
		return graph_store.ErrContextReaderUnavailable
	}
	bindings := make([]graph_store.ImportBinding, 0)
	seenScopes := make(map[scope.CodeScope]struct{})
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindFile {
			continue
		}
		codeScope := scope.CodeScope{WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
			ProjectID: node.ProjectID, ScopeID: node.ScopeID}
		if _, exists := seenScopes[codeScope]; exists {
			continue
		}
		seenScopes[codeScope] = struct{}{}
		items, err := importbinding.ListForFileInScope(c.ctx, reader, codeScope, filePath)
		if err != nil {
			return err
		}
		bindings = append(bindings, items...)
	}
	for _, relation := range importbinding.ProjectRelations(bindings) {
		if !c.scanEdge() {
			break
		}
		if len(c.result.Imports) >= c.budget.limit {
			c.stats.truncate(toolscontract.TruncationReasonLimit)
			break
		}
		c.result.Imports = append(c.result.Imports, toolscontract.ImportRelationInfo{
			Kind: string(relation.Kind), FilePath: relation.FilePath, ImportSiteID: relation.ImportSiteID,
			ImportPath: relation.ImportPath, LocalName: relation.LocalName, ImportedName: relation.ImportedName,
			ExportedName: relation.ExportedName, TargetUnitID: relation.TargetUnitID,
			CandidateUnitIDs: relation.CandidateUnitIDs,
			Line:             relation.StartLine, ResolutionState: basetypes.ResolutionStateName(relation.ResolutionState),
		})
	}
	return nil
}

func matchingFileScopeCount(nodes []*basetypes.Node) int {
	seen := make(map[scope.CodeScope]struct{})
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindFile {
			continue
		}
		seen[scope.CodeScope{WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
			ProjectID: node.ProjectID, ScopeID: node.ScopeID}] = struct{}{}
	}
	return len(seen)
}
func (c *summaryCollector) appendEdge(target *[]toolscontract.EdgeInfo, edge *basetypes.Edge) {
	if len(*target) >= c.budget.limit {
		c.stats.truncate(toolscontract.TruncationReasonLimit)
		return
	}
	*target = append(*target, edgeInfo(edge))
}
func (c *summaryCollector) scanEdge() bool {
	if c.stats.scannedEdges >= c.budget.scanBudget {
		c.stats.truncate(toolscontract.TruncationReasonScanBudget)
		return false
	}
	c.stats.scannedEdges++
	return true
}
func (c *summaryCollector) finish() {
	if len(c.result.KindCounts) == 0 {
		c.result.KindCounts = nil
	}
	sortEdges(c.result.Calls)
	sortEdges(c.result.DataFlows)
	c.result.ScannedNodes = c.stats.scannedNodes
	c.result.ScannedEdges = c.stats.scannedEdges
	c.result.Truncated = c.stats.truncated
	c.result.TruncationReason = c.stats.truncationReason
}
func fileSummaryGraph(ctx context.Context, store graph_store.ContextReader, filePath string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if reader, ok := store.(graph_store.ContextFileSubGraphReader); ok {
		nodes, edges, err := reader.GetFileSubGraphContext(ctx, filePath)
		if err != nil {
			return nil, nil, err
		}
		if err := graph_store.ValidateEdgeOrigins(edges); err != nil {
			return nil, nil, err
		}
		return nodes, edges, nil
	}
	return nil, nil, graph_store.ErrContextReaderUnavailable
}
func boolSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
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
