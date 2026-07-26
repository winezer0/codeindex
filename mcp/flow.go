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

// TaintPaths 根据 source/sink 模式查询污点路径。
//
// 入参：
//   - req：源模式、汇模式、最大深度、结果数量和最小来源分层。
//
// 返回值：
//   - TaintPathsResult：污点路径发现集合。
//   - error：source 或 sink 模式为空时返回 ErrEmptyQuery。
func (s *Service) TaintPaths(req TaintPathsRequest) (TaintPathsResult, error) {
	if req.SourcePattern == "" || req.SinkPattern == "" {
		return TaintPathsResult{}, ErrEmptyQuery
	}
	findings := s.flow.TaintPathsWithTier(
		dataflow.ParsePattern(req.SourcePattern),
		dataflow.ParsePattern(req.SinkPattern),
		req.MaxDepth,
		req.Limit,
		req.MinTier,
	)
	return TaintPathsResult{Findings: findings}, nil
}
