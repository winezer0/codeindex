package mcp

import "github.com/winezer0/codeindex/others/dataflow"

// FlowBetween 查询两个节点之间的数据流路径。
//
// 入参：
//   - req：源节点 ID、汇节点 ID、最大深度、路径数量和最小来源分层。
//
// 返回值：
//   - FlowBetweenResult：数据流路径集合。
//   - error：源或汇节点 ID 为空时返回 ErrEmptyQuery。
func (s *Service) FlowBetween(req FlowBetweenRequest) (FlowBetweenResult, error) {
	if req.SourceID == "" || req.SinkID == "" {
		return FlowBetweenResult{}, ErrEmptyQuery
	}
	paths := s.flow.FlowBetweenWithTier(
		req.SourceID,
		req.SinkID,
		req.MaxDepth,
		req.Limit,
		req.MinTier,
	)
	return FlowBetweenResult{Paths: paths}, nil
}

// FindDataflowPaths 查询多个源节点到多个目标节点之间的有界数据流路径。
//
// 入参：
//   - req：源节点、目标节点、深度、数量、扫描预算和最小来源分层。
//
// 返回值：
//   - DataflowPathsResult：路径证据、扫描量和截断状态。
//   - error：源节点或目标节点集合为空时返回 ErrEmptyQuery。
func (s *Service) FindDataflowPaths(req DataflowPathsRequest) (DataflowPathsResult, error) {
	if len(req.SourceIDs) == 0 || len(req.TargetIDs) == 0 {
		return DataflowPathsResult{}, ErrEmptyQuery
	}
	result := s.flow.FindPaths(dataflow.Query{
		SourceIDs: req.SourceIDs, TargetIDs: req.TargetIDs,
		MaxDepth: req.MaxDepth, Limit: req.Limit, ScanBudget: req.ScanBudget, MinTier: req.MinTier,
	})
	return DataflowPathsResult{
		Paths: result.Paths, ScannedNodes: result.ScannedNodes, ScannedEdges: result.ScannedEdges,
		Truncated: result.Truncated, TruncationReason: result.TruncationReason,
	}, nil
}
