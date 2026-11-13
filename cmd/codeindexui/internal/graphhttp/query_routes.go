package graphhttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

func (s *handler) search(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	request := toolscontract.NodeCatalogRequest{CatalogScope: requestCatalogScope(r),
		Text: strings.TrimSpace(r.URL.Query().Get("q")), Languages: httpapi.Split(r, "language"),
		CatalogPage: toolscontract.CatalogPage{Limit: httpapi.Limit(r)}}
	for _, kind := range httpapi.SelectedGraphKinds(r, "node_kinds") {
		request.Kinds = append(request.Kinds, basetypes.NodeKind(kind))
	}
	nodes := make([]*graphview.Node, 0)
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		result, err := service.QueryNodes(queryContext, request)
		for _, node := range result.Nodes {
			nodes = append(nodes, graphview.PresentNode(node))
		}
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	for _, node := range nodes {
		annotateNodeMatch(node, query)
	}
	httpapi.WriteJSON(w, http.StatusOK, nodes)
}

func annotateNodeMatch(node *graphview.Node, query string) {
	if node == nil || query == "" {
		return
	}
	fields := []struct{ name, value string }{{"name", node.Name}, {"qual_name", node.QualName}, {"file_path", node.FilePath}}
	for _, field := range fields {
		value := strings.ToLower(field.value)
		if value == query {
			node.MatchedField, node.MatchKind = field.name, "exact"
			return
		}
	}
	for _, field := range fields[:2] {
		if strings.HasPrefix(strings.ToLower(field.value), query) {
			node.MatchedField, node.MatchKind = field.name, "prefix"
			return
		}
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field.value), query) {
			node.MatchedField, node.MatchKind = field.name, "contains"
			return
		}
	}
}

func (s *handler) files(w http.ResponseWriter, r *http.Request) { s.fileList(w, r) }

func (s *handler) source(w http.ResponseWriter, r *http.Request) { s.sourceFile(w, r) }

func (s *handler) hotspots(w http.ResponseWriter, r *http.Request) {
	nodeKind := r.URL.Query().Get("node_kind")
	for _, kind := range httpapi.Split(r, "node_kind") {
		if !basetypes.IsCallableNodeKind(basetypes.NodeKind(kind)) {
			httpapi.WriteError(w, http.StatusBadRequest, errors.New("node_kind must be a callable node kind"))
			return
		}
	}
	if !s.state.Metadata().Open {
		httpapi.WriteError(w, http.StatusConflict, httpapi.ErrProjectNotLoaded)
		return
	}
	entrypointOnly, _ := strconv.ParseBool(r.URL.Query().Get("entrypoint_only"))
	includeExternal := false
	if raw := r.URL.Query().Get("include_external"); raw != "" {
		var err error
		includeExternal, err = strconv.ParseBool(raw)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, errors.New("include_external must be a boolean"))
			return
		}
	}
	page := httpapi.QueryInt(r, "page", 1, 1, 100000)
	pageSize := httpapi.QueryInt(r, "page_size", 0, 1, 500)
	if pageSize == 0 {
		pageSize = httpapi.QueryInt(r, "pageSize", 0, 1, 500)
	}
	if pageSize == 0 {
		pageSize = 25
	}
	request := toolscontract.RiskHotspotsRequest{
		WorkspaceID:     r.URL.Query().Get("workspace_id"),
		RepoPrefix:      r.URL.Query().Get("repo_prefix"),
		ProjectID:       r.URL.Query().Get("project_id"),
		ScopeID:         r.URL.Query().Get("scope_id"),
		Package:         r.URL.Query().Get("package"),
		Language:        r.URL.Query().Get("language"),
		File:            r.URL.Query().Get("file"),
		NodeKind:        nodeKind,
		EntrypointOnly:  entrypointOnly,
		IncludeExternal: includeExternal,
		SortBy:          r.URL.Query().Get("sort_by"),
		SortOrder:       r.URL.Query().Get("sort_order"),
		Limit:           pageSize,
		Page:            page,
		PageSize:        pageSize,
	}
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	var result toolscontract.RiskHotspotsResult
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		result, err = service.RiskHotspots(queryContext, request)
		return err
	})
	if errors.Is(err, toolscontract.ErrInvalidHotspotSort) || errors.Is(err, toolscontract.ErrInvalidHotspotNodeKind) {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	if errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		httpapi.WriteJSON(w, http.StatusOK, hotspotResponse{
			Available:          false,
			Reason:             hotspotUnavailableMessage,
			RiskHotspotsResult: toolscontract.RiskHotspotsResult{Hotspots: []toolscontract.RiskHotspot{}},
		})
		return
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusServiceUnavailable, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, projectHotspots(result))
}
