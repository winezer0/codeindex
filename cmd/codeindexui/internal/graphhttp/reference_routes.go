package graphhttp

import (
	"fmt"
	"net/http"
	"strings"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// symbolDepth keeps the lightweight default of the canonical symbol endpoint
// while allowing callers to request the former aggregate endpoint's depth.
func symbolDepth(r *http.Request) int {
	if r.URL.Query().Get("depth") == "" {
		return 1
	}
	return httpapi.Depth(r)
}

func (s *handler) allGraph(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	displayLimit := httpapi.Limit(r)
	searchQuery := strings.TrimSpace(r.URL.Query().Get("q"))
	nodeKinds := httpapi.SelectedGraphKinds(r, "node_kinds")
	if !httpapi.HasQuery(r, "node_kinds") {
		nodeKinds = httpapi.Split(r, "kinds")
	}
	includeUNRS := true
	if r.URL.Query().Get("include_unrs") != "" {
		includeUNRS = httpapi.QueryBool(r, "include_unrs")
	}
	includeIsolated := httpapi.QueryBool(r, "include_isolated") || searchQuery != ""
	edgeKinds := httpapi.SelectedGraphKinds(r, "edge_kinds")
	if !httpapi.HasQuery(r, "edge_kinds") {
		edgeKinds = graphFilterEdgeKinds(nil)
		edgeKinds = append(edgeKinds, basetypes.GetVisualEdgeKinds()...)
		edgeKinds = unique(edgeKinds)
	}
	var candidates []*graphview.Node
	edgesByKind := make(map[string][]*graphview.Relation)
	var projectedEdges []*graphview.Relation
	var truncated bool
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		request := toolscontract.NodeCatalogRequest{CatalogScope: requestCatalogScope(r), Text: searchQuery}
		for _, kind := range nodeKinds {
			request.Kinds = append(request.Kinds, basetypes.NodeKind(kind))
		}
		nodes, clipped, err := collectCodeIndexNodes(queryContext, service, request, max(displayLimit*10, 1000))
		if err != nil {
			return err
		}
		truncated = clipped
		for _, node := range nodes {
			candidates = append(candidates, graphview.PresentNode(node))
		}
		for _, kind := range edgeKinds {
			if basetypes.IsProjectionEdge(basetypes.EdgeKind(kind)) {
				continue
			}
			result, clipped, err := collectCodeIndexEdgeSample(queryContext, service, toolscontract.EdgeCatalogRequest{
				CatalogScope: requestCatalogScope(r), Kinds: []basetypes.EdgeKind{basetypes.EdgeKind(kind)}}, displayLimit*20)
			if err != nil {
				return err
			}
			truncated = truncated || clipped
			for _, edge := range result {
				edgesByKind[kind] = append(edgesByKind[kind], graphview.PresentRelation(edge))
			}
		}
		var projectionClipped bool
		projectedEdges, projectionClipped, err = querySampleProjectionEdges(r, service, candidates, edgeKinds, displayLimit)
		truncated = truncated || projectionClipped
		return err
	})
	if err != nil {
		s.logGraphError(r, "query_graph_sample", err)
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	nodes, edges := sampleGraph(edgesByKind, candidates, displayLimit, graphSampleFilter{
		edgeKinds: edgeKinds, projectedEdges: projectedEdges, includeUNRS: includeUNRS, includeIsolated: includeIsolated,
	})
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"nodes": nodes, "edges": graphview.ProjectEdges(edges), "truncated": truncated || graphSampleTruncated(candidates, nodes, displayLimit)})
}

// graphSampleTruncated reports truncation only when the display cap removed candidates.
// Connected-only sampling can legitimately return fewer nodes than the candidate set.
func graphSampleTruncated(candidates, nodes []*graphview.Node, displayLimit int) bool {
	return displayLimit > 0 && len(nodes) >= displayLimit && len(candidates) > len(nodes)
}

// logGraphError records the internal stage without exposing storage details to HTTP clients.
func (s *handler) logGraphError(r *http.Request, stage string, err error) {
	if s != nil && s.state != nil && s.state.Logger() != nil {
		s.state.Logger().ErrorContext(r.Context(), "graph view query failed", "stage", stage, "error", err)
	}
}

// sampleGraph selects connected nodes first and optionally fills the remaining capacity with isolated nodes.
func sampleGraph(edgesByKind map[string][]*graphview.Relation, candidates []*graphview.Node, displayLimit int, filters ...graphSampleFilter) ([]*graphview.Node, []*graphview.Relation) {
	filter := graphSampleFilter{edgeKinds: basetypes.GetVisualEdgeKinds(), includeUNRS: true}
	if len(filters) > 0 {
		filter = filters[0]
	}
	byID := make(map[string]*graphview.Node, len(candidates))
	for _, node := range candidates {
		byID[node.ID] = node
	}
	selected := make(map[string]bool, displayLimit)
	nodes := make([]*graphview.Node, 0, min(displayLimit, len(candidates)))
	edges := make([]*graphview.Relation, 0, displayLimit*2)
	for _, kind := range filter.edgeKinds {
		if basetypes.IsProjectionEdge(basetypes.EdgeKind(kind)) {
			continue
		}
		kindEdges := edgesByKind[kind]
		for _, edge := range kindEdges {
			if !filter.includeUNRS && basetypes.IsUnresolvedTarget(edge.To) {
				continue
			}
			from, to := byID[edge.From], byID[edge.To]
			if to == nil {
				to = graphview.UnresolvedBoundaryNode(edge)
				if to != nil {
					byID[edge.To] = to
				}
			}
			if from == nil || to == nil || !canSelectEdge(selected, edge, displayLimit) {
				continue
			}
			nodes = appendSelectedNodes(nodes, selected, from, to)
			edges = append(edges, edge)
		}
	}
	for _, edge := range filter.projectedEdges {
		from, to := byID[edge.From], byID[edge.To]
		if from == nil || to == nil || !canSelectEdge(selected, edge, displayLimit) {
			continue
		}
		nodes = appendSelectedNodes(nodes, selected, from, to)
		edges = append(edges, edge)
	}
	if filter.includeIsolated {
		for _, node := range candidates {
			if len(nodes) >= displayLimit {
				break
			}
			if !selected[node.ID] {
				selected[node.ID] = true
				nodes = append(nodes, node)
			}
		}
	}
	return nodes, edges
}

// querySampleProjectionEdges loads one-hop projection edges for the bounded graph sample.
func querySampleProjectionEdges(r *http.Request, query projectionReader, candidates []*graphview.Node, selectedKinds []string, displayLimit int) ([]*graphview.Relation, bool, error) {
	projectionKinds := selectedProjectionKinds(selectedKinds)
	if query == nil || len(projectionKinds) == 0 || displayLimit < 1 {
		return nil, false, nil
	}
	candidateIDs := make(map[string]struct{}, len(candidates))
	for _, node := range candidates {
		if node != nil {
			candidateIDs[node.ID] = struct{}{}
		}
	}
	result := make([]*graphview.Relation, 0, displayLimit)
	seen := make(map[string]struct{}, displayLimit)
	selected := make(map[string]struct{}, len(projectionKinds))
	for _, kind := range projectionKinds {
		selected[kind] = struct{}{}
	}
	roots := make([]string, 0, min(displayLimit, len(candidates)))
	for _, node := range candidates[:min(displayLimit, len(candidates))] {
		if node == nil {
			continue
		}
		roots = append(roots, node.ID)
	}
	neighborhood, err := query.QueryFlowNeighborhood(r.Context(), toolscontract.FlowNeighborhoodRequest{
		RootIDs: roots, Direction: toolscontract.FlowDirectionForward,
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowGraph,
			EdgeKinds: httpapi.ToNodeEdgeKinds(projectionKinds), MaxDepth: 1, Limit: displayLimit * 2},
	})
	if err != nil {
		return nil, false, err
	}
	paths := make([][]*graphview.Relation, 0, len(neighborhood.Paths))
	for _, path := range neighborhood.Paths {
		paths = append(paths, graphview.FlowEdges(path.Edges))
	}
	appendProjectionPaths(&result, seen, selected, candidateIDs, paths)
	return result, neighborhood.Truncated, nil
}

// appendProjectionPaths keeps only selected projection edges within the sampled candidate set.
func appendProjectionPaths(result *[]*graphview.Relation, seen map[string]struct{}, selected, candidates map[string]struct{}, paths [][]*graphview.Relation) {
	for _, path := range paths {
		for _, edge := range path {
			if edge == nil {
				continue
			}
			if _, ok := selected[edge.Kind]; !ok {
				continue
			}
			if _, ok := candidates[edge.From]; !ok {
				continue
			}
			if _, ok := candidates[edge.To]; !ok {
				continue
			}
			key := graphViewEdgeKey(edge)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			*result = append(*result, edge)
		}
	}
}

// selectedProjectionKinds returns query-time edge kinds selected for display.
func selectedProjectionKinds(selected []string) []string {
	result := make([]string, 0, 2)
	for _, kind := range selected {
		if basetypes.IsProjectionEdge(basetypes.EdgeKind(kind)) {
			result = append(result, kind)
		}
	}
	return unique(result)
}

// graphViewEdgeKey preserves distinct projected evidence while suppressing duplicate query results.
func graphViewEdgeKey(edge *graphview.Relation) string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%d\x00%d\x00%s", edge.From, edge.To, edge.Kind, edge.FilePath, edge.Line, edge.SourceCol, edge.Alias)
}

// canSelectEdge reports whether both endpoints fit within the graph node limit.
func canSelectEdge(selected map[string]bool, edge *graphview.Relation, displayLimit int) bool {
	required := 0
	if !selected[edge.From] {
		required++
	}
	if !selected[edge.To] {
		required++
	}
	return len(selected)+required <= displayLimit
}

// appendSelectedNodes adds unseen edge endpoints while preserving edge traversal order.
func appendSelectedNodes(nodes []*graphview.Node, selected map[string]bool, values ...*graphview.Node) []*graphview.Node {
	for _, node := range values {
		if selected[node.ID] {
			continue
		}
		selected[node.ID] = true
		nodes = append(nodes, node)
	}
	return nodes
}

func unique(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result
}
