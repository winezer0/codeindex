package dataflow

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/parser/basetypes"
)

const DefaultScanBudget = 5000

// Query 配置规则无关的多源到多目标数据流路径查询。
type Query struct {
	SourceIDs  []string
	TargetIDs  []string
	MaxDepth   int
	Limit      int
	ScanBudget int
	Confidence querypolicy.ConfidenceFilter
}

// QueryResult 返回路径证据、扫描量和截断状态。
type QueryResult struct {
	Paths            []Path `json:"paths,omitempty"`
	ScannedNodes     int    `json:"scanned_nodes"`
	ScannedEdges     int    `json:"scanned_edges"`
	Truncated        bool   `json:"truncated"`
	TruncationReason string `json:"truncation_reason,omitempty"`
}
type pathSearch struct {
	engine     *Engine
	ctx        context.Context
	targets    map[string]bool
	query      Query
	result     QueryResult
	seenNodes  map[string]bool
	seenPaths  map[string]bool
	stop       bool
	depthBound bool
	err        error
}

// FindPaths 查询多个源节点到多个目标节点之间的有界数据流路径。
func (e *Engine) FindPathsContext(ctx context.Context, query Query) (QueryResult, error) {
	if ctx == nil {
		return QueryResult{}, graph_store.ErrNilContext
	}
	query = normalizeQuery(query)
	if e == nil || e.g == nil || len(query.SourceIDs) == 0 || len(query.TargetIDs) == 0 {
		return QueryResult{}, nil
	}
	var err error
	query.SourceIDs, err = e.existingIDs(ctx, query.SourceIDs)
	if err != nil {
		return QueryResult{}, err
	}
	query.TargetIDs, err = e.existingIDs(ctx, query.TargetIDs)
	if err != nil {
		return QueryResult{}, err
	}
	if len(query.SourceIDs) == 0 || len(query.TargetIDs) == 0 {
		return QueryResult{}, nil
	}
	search := &pathSearch{
		engine: e, ctx: ctx, targets: stringSet(query.TargetIDs), query: query,
		seenNodes: make(map[string]bool), seenPaths: make(map[string]bool),
	}
	for _, sourceID := range uniqueSorted(query.SourceIDs) {
		if search.stop {
			break
		}
		search.fromSource(sourceID)
		if search.err != nil {
			return search.result, search.err
		}
	}
	if e.refiner != nil {
		if _, err := e.refiner.refinePathsContext(ctx, search.result.Paths); err != nil {
			return search.result, err
		}
	}
	rankPaths(search.result.Paths)
	search.finish()
	return search.result, nil
}
func (e *Engine) existingIDs(ctx context.Context, values []string) ([]string, error) {
	out := make([]string, 0, len(values))
	for _, value := range values {
		exists, err := e.endpointExists(ctx, value)
		if err != nil {
			return nil, err
		}
		if exists {
			out = append(out, value)
		}
	}
	return out, nil
}

// endpointExists accepts materialized nodes and queryable graph boundaries.
func (e *Engine) endpointExists(ctx context.Context, id string) (bool, error) {
	node, err := e.g.GetNodeContext(ctx, id)
	if err != nil || node != nil {
		return node != nil, err
	}
	out, err := graph_store.ReadOutEdgesStrict(ctx, e.g, id)
	if err != nil || len(out) > 0 {
		return len(out) > 0, err
	}
	in, err := graph_store.ReadInEdgesStrict(ctx, e.g, id)
	return len(in) > 0, err
}
func normalizeQuery(query Query) Query {
	query.SourceIDs = uniqueSorted(query.SourceIDs)
	query.TargetIDs = uniqueSorted(query.TargetIDs)
	if query.MaxDepth <= 0 {
		query.MaxDepth = DefaultMaxDepth
	}
	if query.Limit <= 0 {
		query.Limit = DefaultMaxPaths
	}
	if query.ScanBudget <= 0 {
		query.ScanBudget = DefaultScanBudget
	}
	return query
}
func (s *pathSearch) fromSource(sourceID string) {
	if sourceID == "" {
		return
	}
	s.seenNodes[sourceID] = true
	if s.targets[sourceID] {
		s.addPath(Path{IDs: []string{sourceID}, Confidence: 1})
		return
	}
	visited := map[string]bool{sourceID: true}
	s.walk(sourceID, 0, []string{sourceID}, nil, visited)
}
func (s *pathSearch) walk(nodeID string, depth int, ids []string, steps []EdgeStep, visited map[string]bool) {
	if s.stop {
		return
	}
	if depth >= s.query.MaxDepth {
		s.checkDepthBoundary(nodeID, visited)
		return
	}
	edgesResult, err := graph_store.ReadOutEdgesStrict(s.ctx, s.engine.g, nodeID)
	if err != nil {
		s.err = err
		s.stop = true
		return
	}
	edges := append([]*basetypes.Edge(nil), edgesResult...)
	sort.SliceStable(edges, func(i, j int) bool { return edgeStableKey(edges[i]) < edgeStableKey(edges[j]) })
	for _, edge := range edges {
		if !s.scanEdge(edge) {
			return
		}
		if edge == nil || !IsDataflowKind(edge.Kind) || visited[edge.To] {
			continue
		}
		origin := edge.Origin
		if !dataflowConfidenceAllows(edge, origin, s.query.Confidence) {
			continue
		}
		step := EdgeStep{
			From: edge.From, To: edge.To, Kind: string(edge.Kind), Origin: origin,
			Vias: append([]string(nil), edge.Vias...),
		}
		nextIDs := appendCopy(ids, edge.To)
		nextSteps := appendStep(steps, step)
		if s.targets[edge.To] {
			s.addPath(Path{IDs: nextIDs, Edges: nextSteps, Confidence: confidenceFromEdges(nextSteps)})
			if s.stop {
				return
			}
			continue
		}
		visited[edge.To] = true
		s.walk(edge.To, depth+1, nextIDs, nextSteps, visited)
		delete(visited, edge.To)
	}
}
func (s *pathSearch) checkDepthBoundary(nodeID string, visited map[string]bool) {
	edgesResult, err := graph_store.ReadOutEdgesStrict(s.ctx, s.engine.g, nodeID)
	if err != nil {
		s.err = err
		s.stop = true
		return
	}
	edges := append([]*basetypes.Edge(nil), edgesResult...)
	sort.SliceStable(edges, func(i, j int) bool { return edgeStableKey(edges[i]) < edgeStableKey(edges[j]) })
	for _, edge := range edges {
		if !s.scanEdge(edge) {
			return
		}
		if edge == nil || !IsDataflowKind(edge.Kind) || visited[edge.To] {
			continue
		}
		origin := edge.Origin
		if dataflowConfidenceAllows(edge, origin, s.query.Confidence) {
			s.depthBound = true
			return
		}
	}
}

// dataflowConfidenceAllows applies the same Origin/score/state policy as call
// graph queries. Legacy edges without Origin are classified before filtering.
func dataflowConfidenceAllows(edge *basetypes.Edge, origin string, filter querypolicy.ConfidenceFilter) bool {
	if edge == nil {
		return false
	}
	if edge.Origin == origin {
		return traverse.ConfidenceAllows(edge, filter)
	}
	copy := *edge
	copy.Origin = origin
	return traverse.ConfidenceAllows(&copy, filter)
}
func (s *pathSearch) scanEdge(edge *basetypes.Edge) bool {
	if s.result.ScannedEdges >= s.query.ScanBudget {
		s.result.Truncated = true
		s.result.TruncationReason = "scan_budget"
		s.stop = true
		return false
	}
	s.result.ScannedEdges++
	if edge != nil && !s.seenNodes[edge.To] {
		s.seenNodes[edge.To] = true
	}
	return true
}
func (s *pathSearch) addPath(path Path) {
	key := pathStableKey(path)
	if s.seenPaths[key] {
		return
	}
	s.seenPaths[key] = true
	s.result.Paths = append(s.result.Paths, path)
	if len(s.result.Paths) >= s.query.Limit {
		s.result.Truncated = true
		s.result.TruncationReason = "limit"
		s.stop = true
	}
}
func (s *pathSearch) finish() {
	s.result.ScannedNodes = len(s.seenNodes)
	if !s.result.Truncated && s.depthBound {
		s.result.Truncated = true
		s.result.TruncationReason = "max_depth"
	}
}
func uniqueSorted(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
func stringSet(values []string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, value := range values {
		out[value] = true
	}
	return out
}
func appendCopy(values []string, value string) []string {
	return append(append([]string(nil), values...), value)
}
func appendStep(values []EdgeStep, value EdgeStep) []EdgeStep {
	return append(append([]EdgeStep(nil), values...), value)
}
func pathStableKey(path Path) string {
	parts := append([]string(nil), path.IDs...)
	for _, edge := range path.Edges {
		parts = append(parts, edge.From, edge.To, edge.Kind, edge.Origin)
	}
	return strings.Join(parts, "\x00")
}
func edgeStableKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind)
}
