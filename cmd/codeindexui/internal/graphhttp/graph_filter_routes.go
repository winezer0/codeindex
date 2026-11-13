package graphhttp

import (
	"net/http"
	"sort"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

type graphSampleFilter struct {
	edgeKinds       []string
	projectedEdges  []*graphview.Relation
	includeUNRS     bool
	includeIsolated bool
}

// graphFilterOptions exposes the observed database types used by graph filters.
type graphFilterOptions struct {
	NodeKinds         []string `json:"node_kinds"`
	EdgeKinds         []string `json:"edge_kinds"`
	CallableNodeKinds []string `json:"callable_node_kinds"`
	Truncated         bool     `json:"truncated,omitempty"`
}

// graphOptions returns node and edge kinds observed in the active graph scope.
func (s *handler) graphOptions(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	var stats toolscontract.GraphStats
	var edges []toolscontract.EdgeInfo
	err := s.state.WithConnectionService(r.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		stats, err = service.QueryStatistics(r.Context(), toolscontract.StatsQuery{
			WorkspaceID: httpapi.Scope(r).WorkspaceID, RepoPrefix: httpapi.Scope(r).RepoPrefix,
			ProjectID: httpapi.Scope(r).ProjectID, ScopeID: httpapi.Scope(r).ScopeID, Packages: httpapi.Split(r, "package"),
		})
		if err != nil {
			return err
		}
		edges, err = collectCodeIndexEdges(r.Context(), service, toolscontract.EdgeCatalogRequest{CatalogScope: requestCatalogScope(r)})
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, graphFilterOptions{
		NodeKinds: sortedCountKeys(stats.NodeKinds), EdgeKinds: nativeGraphFilterEdgeKinds(edges), CallableNodeKinds: callableGraphNodeKinds(stats.NodeKinds),
	})
}

func callableGraphNodeKinds(counts map[string]int) []string {
	result := make([]string, 0)
	for kind := range counts {
		if basetypes.IsCallableNodeKind(basetypes.NodeKind(kind)) {
			result = append(result, kind)
		}
	}
	sort.Strings(result)
	return result
}

func graphFilterEdgeKinds(edges []*graphview.Relation) []string {
	result := graphEdgeKinds(edges)
	seen := make(map[string]struct{}, len(result)+2)
	for _, kind := range result {
		seen[kind] = struct{}{}
	}
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeRouteToHandler, basetypes.EdgeMethodDispatchTo} {
		value := string(kind)
		if _, exists := seen[value]; !exists {
			result = append(result, value)
		}
	}
	sort.Strings(result)
	return result
}

// nativeGraphFilterEdgeKinds combines observed relations with query-only flow projections.
func nativeGraphFilterEdgeKinds(edges []toolscontract.EdgeInfo) []string {
	kinds := map[string]bool{string(basetypes.EdgeRouteToHandler): true, string(basetypes.EdgeMethodDispatchTo): true}
	for _, edge := range edges {
		kinds[string(edge.Kind)] = true
	}
	return sortedBoolKeys(kinds)
}
