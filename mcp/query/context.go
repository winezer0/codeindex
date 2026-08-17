package query

import (
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/parser/basetypes"
)

// GetSymbolContext 查询单个符号的定义信息、邻接边、调用关系和数据流邻接边。
//
// 入参：
//   - req：节点 ID 或查询文本，以及边数量和边类型过滤条件。
//
// 返回值：
//   - SymbolContextResult：符号上下文。
//   - error：节点无法解析时返回 ErrNodeNotFound。
func (s *Service) GetSymbolContext(req SymbolContextRequest) (SymbolContextResult, error) {
	query := req.ID
	if query == "" {
		query = req.Query
	}
	n, err := s.resolveNode(query)
	if err != nil {
		return SymbolContextResult{}, err
	}
	limit := req.MaxEdges
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	kinds := edgeKindSet(req.EdgeKinds)
	inEdges := readInEdges(s.store, n.ID)
	outEdges := readOutEdges(s.store, n.ID)
	result := SymbolContextResult{
		Node:      nodeInfo(n),
		InEdges:   edgeInfos(inEdges, limit, kinds),
		OutEdges:  edgeInfos(outEdges, limit, kinds),
		Callers:   s.nodesFromEdges(inEdges, true, basetypes.EdgeCalls, limit),
		Callees:   s.nodesFromEdges(outEdges, false, basetypes.EdgeCalls, limit),
		DataFlows: s.symbolDataflowEdges(n.ID, inEdges, outEdges, limit),
	}
	if req.ID == "" && req.Query != "" && len(readNodesByName(s.store, req.Query)) > 1 {
		result.Uncertainties = []string{"symbol_query_is_ambiguous"}
	}
	return result, nil
}

func (s *Service) nodesFromEdges(
	edges []*basetypes.Edge,
	useFrom bool,
	kind basetypes.EdgeKind,
	limit int,
) []NodeInfo {
	out := make([]NodeInfo, 0, min(len(edges), limit))
	seen := make(map[string]bool, len(edges))
	for _, e := range edges {
		if e == nil || e.Kind != kind {
			continue
		}
		id := e.To
		if useFrom {
			id = e.From
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		if n := readNode(s.store, id); n != nil {
			out = append(out, nodeInfo(n))
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

func dataflowEdges(inEdges, outEdges []*basetypes.Edge, limit int) []EdgeInfo {
	out := make([]EdgeInfo, 0, limit)
	add := func(edges []*basetypes.Edge) {
		for _, e := range edges {
			if e == nil || !dataflow.IsDataflowKind(e.Kind) {
				continue
			}
			out = append(out, edgeInfo(e))
			if len(out) >= limit {
				return
			}
		}
	}
	add(inEdges)
	if len(out) < limit {
		add(outEdges)
	}
	return out
}

func (s *Service) symbolDataflowEdges(
	nodeID string,
	inEdges []*basetypes.Edge,
	outEdges []*basetypes.Edge,
	limit int,
) []EdgeInfo {
	out := dataflowEdges(inEdges, outEdges, limit)
	if len(out) >= limit {
		return out
	}
	for _, e := range inEdges {
		if e == nil {
			continue
		}
		if e.Kind != basetypes.EdgeParamOf && e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		out = append(out, dataflowEdges(readInEdges(s.store, e.From), readOutEdges(s.store, e.From), limit-len(out))...)
		if len(out) >= limit {
			return out
		}
	}
	for _, e := range readOutEdges(s.store, nodeID) {
		if e == nil || e.Kind != basetypes.EdgeDefines {
			continue
		}
		out = append(out, dataflowEdges(readInEdges(s.store, e.To), readOutEdges(s.store, e.To), limit-len(out))...)
		if len(out) >= limit {
			return out
		}
	}
	return out
}
