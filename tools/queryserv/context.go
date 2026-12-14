package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// GetSymbolContext 查询单个符号的定义信息、邻接边、调用关系和数据流邻接边。
//
// 入参：
//   - req：节点 ID 或查询文本，以及边数量和边类型过滤条件。
//
// 返回值：
//   - toolscontract.SymbolContextResult：符号上下文。
//   - error：节点无法解析时返回 toolscontract.ErrNodeNotFound。
func (s *Service) GetSymbolContext(ctx context.Context, req toolscontract.SymbolContextRequest) (toolscontract.SymbolContextResult, error) {
	query := req.ID
	if query == "" {
		query = req.Query
	}
	filter := requestScopeFilter(req.WorkspaceID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	var (
		n   *basetypes.Node
		err error
	)
	if req.ID != "" {
		// An explicit node ID is already an exact identity. Resolve it by primary key
		// instead of sending it through fuzzy/text candidate discovery.
		n, err = readNode(ctx, s.store, req.ID)
		if err != nil {
			return toolscontract.SymbolContextResult{}, err
		}
		if !nodeMatchesScopeFilter(n, filter) {
			return toolscontract.SymbolContextResult{}, toolscontract.ErrNodeNotFound
		}
	} else {
		n, err = s.resolveNodeSearch(ctx, query, filter)
		if err != nil {
			return toolscontract.SymbolContextResult{}, err
		}
	}
	limit := req.MaxEdges
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	kinds := edgeKindSet(req.EdgeKinds)
	inEdges, err := readInEdges(ctx, s.store, n.ID)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	outEdges, err := readOutEdges(ctx, s.store, n.ID)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	inEdges, err = filterEdgesByScope(ctx, s.store, inEdges, filter)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	outEdges, err = filterEdgesByScope(ctx, s.store, outEdges, filter)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	callers, err := s.nodesFromEdges(ctx, inEdges, true, basetypes.EdgeCalls, limit, filter)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	callees, err := s.nodesFromEdges(ctx, outEdges, false, basetypes.EdgeCalls, limit, filter)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	dataFlows, err := s.symbolDataflowEdges(ctx, n.ID, inEdges, outEdges, limit, filter)
	if err != nil {
		return toolscontract.SymbolContextResult{}, err
	}
	result := toolscontract.SymbolContextResult{
		Node:      nodeInfo(n),
		InEdges:   edgeInfos(inEdges, limit, kinds),
		OutEdges:  edgeInfos(outEdges, limit, kinds),
		Callers:   callers,
		Callees:   callees,
		DataFlows: dataFlows,
	}
	if req.ID == "" && req.Query != "" {
		queryNodes, err := readScopedTextNodes(ctx, s.store, req.Query, filter)
		if err != nil {
			return toolscontract.SymbolContextResult{}, err
		}
		if len(queryNodes) > 1 {
			result.Uncertainties = []string{"symbol_query_is_ambiguous"}
		}
	}
	return result, nil
}
func (s *Service) nodesFromEdges(
	ctx context.Context,
	edges []*basetypes.Edge,
	useFrom bool,
	kind basetypes.EdgeKind,
	limit int,
	filter toolscontract.ScopeFilter,
) ([]toolscontract.NodeInfo, error) {
	out := make([]toolscontract.NodeInfo, 0, min(len(edges), limit))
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
		n, err := readNode(ctx, s.store, id)
		if err != nil {
			return nil, err
		}
		if nodeMatchesScopeFilter(n, filter) {
			out = append(out, nodeInfo(n))
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}
func dataflowEdges(inEdges, outEdges []*basetypes.Edge, limit int) []toolscontract.EdgeInfo {
	out := make([]toolscontract.EdgeInfo, 0, limit)
	add := func(edges []*basetypes.Edge) {
		for _, e := range edges {
			if e == nil || !basetypes.IsDataFlowKind(e.Kind) {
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
	ctx context.Context,
	nodeID string,
	inEdges []*basetypes.Edge,
	outEdges []*basetypes.Edge,
	limit int,
	filter toolscontract.ScopeFilter,
) ([]toolscontract.EdgeInfo, error) {
	var err error
	inEdges, err = filterEdgesByScope(ctx, s.store, inEdges, filter)
	if err != nil {
		return nil, err
	}
	outEdges, err = filterEdgesByScope(ctx, s.store, outEdges, filter)
	if err != nil {
		return nil, err
	}
	out := dataflowEdges(inEdges, outEdges, limit)
	if len(out) >= limit {
		return out, nil
	}
	for _, e := range inEdges {
		if e == nil {
			continue
		}
		if e.Kind != basetypes.EdgeParamOf && e.Kind != basetypes.EdgeMemberOf {
			continue
		}
		inEdges, err := readInEdges(ctx, s.store, e.From)
		if err != nil {
			return nil, err
		}
		outEdges, err := readOutEdges(ctx, s.store, e.From)
		if err != nil {
			return nil, err
		}
		scoped, scopeErr := dataflowEdgesForScope(ctx, s.store, inEdges, outEdges, limit-len(out), filter)
		if scopeErr != nil {
			return nil, scopeErr
		}
		out = append(out, scoped...)
		if len(out) >= limit {
			return out, nil
		}
	}
	outEdges, err = readOutEdges(ctx, s.store, nodeID)
	if err != nil {
		return nil, err
	}
	for _, e := range outEdges {
		if e == nil || e.Kind != basetypes.EdgeDefines {
			continue
		}
		inEdges, err := readInEdges(ctx, s.store, e.To)
		if err != nil {
			return nil, err
		}
		outEdges, err := readOutEdges(ctx, s.store, e.To)
		if err != nil {
			return nil, err
		}
		scoped, scopeErr := dataflowEdgesForScope(ctx, s.store, inEdges, outEdges, limit-len(out), filter)
		if scopeErr != nil {
			return nil, scopeErr
		}
		out = append(out, scoped...)
		if len(out) >= limit {
			return out, nil
		}
	}
	return out, nil
}
func dataflowEdgesForScope(ctx context.Context, store graph_store.ContextReader, inEdges, outEdges []*basetypes.Edge, limit int, filter toolscontract.ScopeFilter) ([]toolscontract.EdgeInfo, error) {
	inEdges, err := filterEdgesByScope(ctx, store, inEdges, filter)
	if err != nil {
		return nil, err
	}
	outEdges, err = filterEdgesByScope(ctx, store, outEdges, filter)
	if err != nil {
		return nil, err
	}
	return dataflowEdges(inEdges, outEdges, limit), nil
}
