package mcp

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
