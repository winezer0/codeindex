package queryserv

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/others/dataflow"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// queryDataflowAnchorNodes projects unresolved edge endpoints without persisting nodes.
func queryDataflowAnchorNodes(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Node, error) {
	nodes, err := readAllNodes(ctx, store)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	edges, err := readAllEdges(ctx, store)
	if err != nil {
		return nil, err
	}
	for _, edge := range edges {
		if edge == nil || !isDataflowEdge(edge.Kind) {
			continue
		}
		addQueryEndpoint(byID, edge.From, edge)
		addQueryEndpoint(byID, edge.To, edge)
	}
	result := make([]*basetypes.Node, 0, len(byID))
	for _, node := range byID {
		result = append(result, node)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

// isDataflowEdge reports whether an edge participates in flow traversal.
func isDataflowEdge(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeValueFlow || kind == basetypes.EdgeArgOf || kind == basetypes.EdgeReturnsTo
}

// addQueryEndpoint adds one query-only endpoint when no materialized node exists.
func addQueryEndpoint(nodes map[string]*basetypes.Node, id string, edge *basetypes.Edge) {
	if id == "" || nodes[id] != nil {
		return
	}
	target := basetypes.ToNodeFromID(id)
	if target.SymbolName() == "" {
		return
	}
	filePath := target.FilePath
	if filePath == "" {
		filePath = edge.SourceFile
	}
	nodes[id] = &basetypes.Node{
		ID: id, Kind: target.NodeKind, Name: target.SymbolName(), QualName: target.QualName,
		FilePath: filePath, StartLine: target.StartLine, Language: target.Language,
		RepoPrefix: target.RepoPrefix, WorkspaceID: target.WorkspaceID,
		ProjectID: target.ProjectID, ScopeID: target.ScopeID,
	}
}

// FlowBetween 查询两个节点之间的数据流路径。
//
// 入参：
//   - req：源节点 ID、汇节点 ID、最大深度、路径数量和最小来源分层。
//
// 返回值：
//   - toolscontract.FlowBetweenResult：数据流路径集合。
//   - error：源或汇节点 ID 为空时返回 toolscontract.ErrEmptyQuery。
func (s *Service) FlowBetween(ctx context.Context, req toolscontract.FlowBetweenRequest) (toolscontract.FlowBetweenResult, error) {
	if req.SourceID == "" || req.SinkID == "" {
		return toolscontract.FlowBetweenResult{}, toolscontract.ErrEmptyQuery
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	if err := validateScopedNodeIDs(ctx, s.store, []string{req.SourceID, req.SinkID}, filter); err != nil {
		return toolscontract.FlowBetweenResult{}, err
	}
	budget := normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget)
	result, err := s.flow.FindPathsContext(ctx, dataflow.Query{
		SourceIDs: []string{req.SourceID}, TargetIDs: []string{req.SinkID},
		MaxDepth: budget.maxDepth, Limit: budget.limit, ScanBudget: budget.scanBudget, Confidence: toGraphQueryConfidence(req.Confidence),
	})
	if err != nil {
		return toolscontract.FlowBetweenResult{}, wrapBackendError("dataflow", err)
	}
	result.Paths, err = filterDataflowPaths(ctx, s.store, result.Paths, filter)
	if err != nil {
		return toolscontract.FlowBetweenResult{}, err
	}
	return toolscontract.FlowBetweenResult{
		Paths: result.Paths, ScannedNodes: result.ScannedNodes, ScannedEdges: result.ScannedEdges,
		Truncated: result.Truncated, TruncationReason: result.TruncationReason,
	}, nil
}

// FindDataflowPaths 查询多个源节点到多个目标节点之间的有界数据流路径。
//
// 入参：
//   - req：源节点、目标节点、深度、数量、扫描预算和最小来源分层。
//
// 返回值：
//   - toolscontract.DataflowPathsResult：路径证据、扫描量和截断状态。
//   - error：源节点或目标节点集合为空时返回 toolscontract.ErrEmptyQuery。
func (s *Service) FindDataflowPaths(ctx context.Context, req toolscontract.DataflowPathsRequest) (toolscontract.DataflowPathsResult, error) {
	if len(req.SourceIDs) == 0 || len(req.TargetIDs) == 0 {
		return toolscontract.DataflowPathsResult{}, toolscontract.ErrEmptyQuery
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	if err := validateScopedNodeIDs(ctx, s.store, append(append([]string(nil), req.SourceIDs...), req.TargetIDs...), filter); err != nil {
		return toolscontract.DataflowPathsResult{}, err
	}
	budget := normalizeBudget(req.Limit, req.MaxDepth, req.ScanBudget)
	result, err := s.flow.FindPathsContext(ctx, dataflow.Query{
		SourceIDs: req.SourceIDs, TargetIDs: req.TargetIDs,
		MaxDepth: budget.maxDepth, Limit: budget.limit, ScanBudget: budget.scanBudget, Confidence: toGraphQueryConfidence(req.Confidence),
	})
	if err != nil {
		return toolscontract.DataflowPathsResult{}, wrapBackendError("dataflow", err)
	}
	result.Paths, err = filterDataflowPaths(ctx, s.store, result.Paths, filter)
	if err != nil {
		return toolscontract.DataflowPathsResult{}, err
	}
	return toolscontract.DataflowPathsResult{
		Paths: result.Paths, ScannedNodes: result.ScannedNodes, ScannedEdges: result.ScannedEdges,
		Truncated: result.Truncated, TruncationReason: result.TruncationReason,
	}, nil
}
func validateScopedNodeIDs(ctx context.Context, store graph_store.ContextReader, ids []string, filter toolscontract.ScopeFilter) error {
	if scopeFilterEmpty(filter) {
		return nil
	}
	for _, id := range ids {
		node, err := readNode(ctx, store, id)
		if err != nil {
			return err
		}
		if !nodeMatchesScopeFilter(node, filter) {
			return toolscontract.ErrNodeNotFound
		}
	}
	return nil
}
func filterDataflowPaths(ctx context.Context, store graph_store.ContextReader, paths []dataflow.Path, filter toolscontract.ScopeFilter) ([]dataflow.Path, error) {
	if scopeFilterEmpty(filter) {
		return paths, nil
	}
	out := make([]dataflow.Path, 0, len(paths))
	for _, path := range paths {
		matched, err := nodeIDsMatchScope(ctx, store, path.IDs, filter)
		if err != nil {
			return nil, err
		}
		if matched {
			out = append(out, path)
		}
	}
	return out, nil
}
