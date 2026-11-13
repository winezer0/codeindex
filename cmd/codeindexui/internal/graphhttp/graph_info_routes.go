package graphhttp

import (
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// factScope selects displayed provenance inside the queried snapshot.
type factScope string

const graphInfoQueryLimit = 100000

const (
	factScopeCombined factScope = "combined"
	factScopeBase     factScope = "base"
	factScopeEnriched factScope = "enriched"
)

type graphInfoPage[T any] struct {
	Items      []T                 `json:"items"`
	Total      int                 `json:"total"`
	Page       int                 `json:"page"`
	PageSize   int                 `json:"page_size"`
	TotalPages int                 `json:"total_pages"`
	Kinds      []string            `json:"kinds"`
	FlowKinds  map[string][]string `json:"flow_kinds,omitempty"`
	Truncated  bool                `json:"truncated,omitempty"`
}

func (s *handler) nodeInfo(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	page, pageSize := pageParams(r)
	request := toolscontract.NodeCatalogRequest{CatalogScope: requestCatalogScope(r),
		CatalogPage: toolscontract.CatalogPage{Limit: pageSize, Offset: (page - 1) * pageSize},
		Text:        strings.TrimSpace(r.URL.Query().Get("q"))}
	for _, kind := range httpapi.Split(r, "kind") {
		request.Kinds = append(request.Kinds, basetypes.NodeKind(kind))
	}
	var nodes []toolscontract.NodeInfo
	var stats toolscontract.GraphStats
	var total int
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		result, err := service.QueryNodes(queryContext, request)
		if err != nil {
			return err
		}
		nodes = result.Nodes
		stats, err = service.QueryStatistics(queryContext, toolscontract.StatsQuery{
			WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: request.ProjectID,
			ScopeID: request.ScopeID, Packages: request.Packages})
		if err != nil {
			return err
		}
		total = stats.TotalNodes
		if request.Text != "" {
			countRequest := request
			countRequest.CatalogPage = toolscontract.CatalogPage{ExpectedSnapshotIdentity: result.SnapshotIdentity}
			matched, _, err := collectCodeIndexNodes(queryContext, service, countRequest, 0)
			if err != nil {
				return err
			}
			total = len(matched)
		} else if len(request.Kinds) > 0 {
			total = 0
			for _, kind := range request.Kinds {
				total += stats.NodeKinds[string(kind)]
			}
		}
		return nil
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	items := make([]*graphview.Node, 0, len(nodes))
	for _, node := range nodes {
		items = append(items, graphview.PresentNode(node))
	}
	httpapi.WriteJSON(w, http.StatusOK, graphInfoPage[*graphview.Node]{Items: items, Total: total, Page: page, PageSize: pageSize,
		TotalPages: max(1, (total+pageSize-1)/pageSize), Kinds: sortedCountKeys(stats.NodeKinds)})
}

func (s *handler) edgeInfo(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	factScope, err := requestFactScope(r)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	var edges []toolscontract.EdgeInfo
	err = s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		edges, err = collectCodeIndexEdges(queryContext, service, toolscontract.EdgeCatalogRequest{CatalogScope: requestCatalogScope(r)})
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	kinds := make(map[string]bool)
	filtered := make([]toolscontract.EdgeInfo, 0, len(edges))
	selected := httpapi.Split(r, "kind")
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	includeUNRS := !httpapi.HasQuery(r, "include_unrs") || httpapi.QueryBool(r, "include_unrs")
	for _, edge := range edges {
		if !nativeFactScopeMatches(edge, factScope) || (!includeUNRS && basetypes.IsUnresolvedTarget(edge.To)) {
			continue
		}
		kind := string(edge.Kind)
		kinds[kind] = true
		if len(selected) > 0 && !containsFold(selected, kind) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(kind+" "+edge.From+" "+edge.To+" "+edge.SourceFile+" "+edge.Alias), search) {
			continue
		}
		filtered = append(filtered, edge)
	}
	page, pageSize := pageParams(r)
	total := len(filtered)
	start := min((page-1)*pageSize, total)
	end := min(start+pageSize, total)
	httpapi.WriteJSON(w, http.StatusOK, graphInfoPage[graphview.NativeEdge]{
		Items: graphview.NativeEdges(filtered[start:end]), Total: total, Page: page, PageSize: pageSize,
		TotalPages: max(1, (total+pageSize-1)/pageSize), Kinds: sortedBoolKeys(kinds), FlowKinds: basetypes.FlowKindGroups(kinds),
	})
}

func nativeFactScopeMatches(edge toolscontract.EdgeInfo, scope factScope) bool {
	isEnriched := edge.FactOrigin == graphquery.FactOriginEnriched
	return scope == factScopeCombined || (scope == factScopeEnriched && isEnriched) || (scope == factScopeBase && !isEnriched)
}

type contractRelationView struct {
	Edge     *graphview.Edge `json:"edge"`
	FromNode *graphview.Node `json:"from_node,omitempty"`
	ToNode   *graphview.Node `json:"to_node,omitempty"`
}

type contractRelationsResponse struct {
	Relations []*contractRelationView `json:"relations"`
}

// unrsInfo returns virtual unresolved targets and every persisted edge that
// points to them. UNRS targets are query projections, never persisted nodes.
func (s *handler) unrsInfo(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	var nativeEdges []toolscontract.EdgeInfo
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		nativeEdges, err = collectCodeIndexEdges(queryContext, service, toolscontract.EdgeCatalogRequest{CatalogScope: requestCatalogScope(r)})
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	factScope, err := requestFactScope(r)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	edges := make([]*graphview.Relation, 0, len(nativeEdges))
	for _, edge := range nativeEdges {
		if nativeFactScopeMatches(edge, factScope) {
			edges = append(edges, graphview.PresentRelation(edge))
		}
	}
	allEdges := make([]*graphview.Relation, 0, len(edges))
	byID := make(map[string]*graphview.Node)
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	mode := r.URL.Query().Get("mode")
	selectedKinds := httpapi.Split(r, "kind")
	kinds := make(map[string]bool)
	for _, edge := range edges {
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		kinds[edge.Kind] = true
		if mode == "edges" && len(selectedKinds) > 0 && !containsFold(selectedKinds, edge.Kind) {
			continue
		}
		if !unrsMatches(search, edge, mode != "edges") {
			continue
		}
		allEdges = append(allEdges, edge)
		if _, exists := byID[edge.To]; !exists {
			byID[edge.To] = unresolvedInfoNode(edge)
		}
	}
	page, pageSize := pageParams(r)
	if mode == "edges" {
		httpapi.WriteJSON(w, http.StatusOK, graphInfoPage[*graphview.Edge]{
			Items: pageEdges(allEdges, page, pageSize), Total: len(allEdges), Page: page, PageSize: pageSize,
			TotalPages: max(1, (len(allEdges)+pageSize-1)/pageSize), Kinds: sortedBoolKeys(kinds), FlowKinds: basetypes.FlowKindGroups(kinds),
		})
		return
	}
	nodes := make([]*graphview.Node, 0, len(byID))
	for _, node := range byID {
		if len(selectedKinds) > 0 && !containsFold(selectedKinds, node.Kind) {
			continue
		}
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	nodeKinds := make(map[string]bool)
	for _, node := range byID {
		nodeKinds[node.Kind] = true
	}
	httpapi.WriteJSON(w, http.StatusOK, graphInfoPage[*graphview.Node]{
		Items: pageNodes(nodes, page, pageSize), Total: len(nodes), Page: page, PageSize: pageSize,
		TotalPages: max(1, (len(nodes)+pageSize-1)/pageSize), Kinds: sortedBoolKeys(nodeKinds),
	})
}

// contractRelations returns provider, consumer, and matching contract relations.
func (s *handler) contractRelations(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	factScope, err := requestFactScope(r)
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	var contracts []toolscontract.NodeInfo
	var edges []toolscontract.EdgeInfo
	err = s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		contracts, _, err = collectCodeIndexNodes(queryContext, service, toolscontract.NodeCatalogRequest{
			CatalogScope: requestCatalogScope(r), Kinds: []basetypes.NodeKind{basetypes.KindContract}}, 0)
		if err != nil {
			return err
		}
		edges, err = collectCodeIndexEdges(queryContext, service, toolscontract.EdgeCatalogRequest{CatalogScope: requestCatalogScope(r)})
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	byID := make(map[string]*graphview.Node, len(contracts))
	for _, node := range contracts {
		byID[node.ID] = graphview.PresentNode(node)
	}
	relations := make([]*contractRelationView, 0)
	for _, edge := range edges {
		if !nativeFactScopeMatches(edge, factScope) {
			continue
		}
		from, to := byID[edge.From], byID[edge.To]
		if from == nil && to == nil {
			continue
		}
		relations = append(relations, &contractRelationView{Edge: graphview.ProjectEdge(graphview.PresentRelation(edge)), FromNode: from, ToNode: to})
	}
	sort.SliceStable(relations, func(i, j int) bool {
		return relations[i].Edge.From < relations[j].Edge.From || (relations[i].Edge.From == relations[j].Edge.From && relations[i].Edge.To < relations[j].Edge.To)
	})
	httpapi.WriteJSON(w, http.StatusOK, contractRelationsResponse{Relations: relations})
}

func requestFactScope(r *http.Request) (factScope, error) {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("facts")))
	if value == "" || value == string(factScopeCombined) {
		return factScopeCombined, nil
	}
	if value == string(factScopeBase) {
		return factScopeBase, nil
	}
	if value == string(factScopeEnriched) {
		return factScopeEnriched, nil
	}
	return "", fmt.Errorf("invalid facts scope %q", value)
}

func filterFactScope(edges []*graphview.Relation, scope factScope) []*graphview.Relation {
	if scope == factScopeCombined {
		return edges
	}
	result := make([]*graphview.Relation, 0, len(edges))
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		isEnriched := edge.FactOrigin == "enriched_facts"
		if (scope == factScopeEnriched && isEnriched) || (scope == factScopeBase && !isEnriched) {
			result = append(result, edge)
		}
	}
	return result
}

func unresolvedInfoNode(edge *graphview.Relation) *graphview.Node {
	target := basetypes.ToNodeFromID(edge.To)
	node := graphview.UnresolvedBoundaryNode(edge)
	if node == nil {
		return nil
	}
	node.Kind = string(target.NodeKind)
	node.Package = target.PkgName
	node.ProjectID, node.ScopeID = target.ProjectID, target.ScopeID
	node.RepoPrefix, node.WorkspaceID = target.RepoPrefix, target.WorkspaceID
	node.ResolutionState = basetypes.ResolutionUnresolved
	node.External = true
	return node
}

func unrsMatches(search string, edge *graphview.Relation, nodeOnly bool) bool {
	if search == "" {
		return true
	}
	if nodeOnly {
		return strings.Contains(strings.ToLower(edge.To), search)
	}
	target := basetypes.ToNodeFromID(edge.To)
	text := strings.ToLower(edge.Kind + " " + edge.From + " " + edge.To + " " + edge.FilePath + " " + target.Name + " " + target.PkgName)
	return strings.Contains(text, search)
}

func pageNodes(nodes []*graphview.Node, page, pageSize int) []*graphview.Node {
	start := min((page-1)*pageSize, len(nodes))
	return nodes[start:min(start+pageSize, len(nodes))]
}

func pageEdges(edges []*graphview.Relation, page, pageSize int) []*graphview.Edge {
	start := min((page-1)*pageSize, len(edges))
	return graphview.ProjectEdges(edges[start:min(start+pageSize, len(edges))])
}

func graphEdgeKinds(edges []*graphview.Relation) []string {
	kinds := make(map[string]bool)
	for _, edge := range edges {
		if edge != nil {
			kinds[edge.Kind] = true
		}
	}
	return sortedBoolKeys(kinds)
}

func sortedCountKeys(values map[string]int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedBoolKeys(values map[string]bool) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), target) {
			return true
		}
	}
	return false
}
