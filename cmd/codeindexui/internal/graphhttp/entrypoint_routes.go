package graphhttp

import (
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

type entrypointResponse struct {
	Items        []toolscontract.EntrypointFinding `json:"items"`
	Total        int                               `json:"total"`
	TotalExact   bool                              `json:"total_exact"`
	ScannedNodes int                               `json:"scanned_nodes"`
	Page         int                               `json:"page"`
	PageSize     int                               `json:"page_size"`
	TotalPages   int                               `json:"total_pages"`
	Truncation   toolscontract.QueryTruncation     `json:"truncation"`
}

// entrypointInfo adapts HTTP pagination to the shared owner's canonical entry discovery.
func (s *handler) entrypointInfo(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	page := httpapi.QueryInt(r, "page", 1, 1, 100000)
	pageSize := httpapi.QueryInt(r, "page_size", 0, 1, 500)
	if pageSize == 0 {
		pageSize = httpapi.QueryInt(r, "pageSize", 25, 1, 500)
	}
	scope := httpapi.Scope(r)
	var native toolscontract.FindEntrypointsResult
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		native, err = service.FindEntrypoints(queryContext, toolscontract.FindEntrypointsRequest{
			WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, ScopeID: scope.ScopeID,
			Package: r.URL.Query().Get("package"), Language: r.URL.Query().Get("language"),
			IncludeTests: httpapi.QueryBool(r, "include_tests"), IncludeModules: true,
			Limit: pageSize, Offset: (page - 1) * pageSize, ScanBudget: graphInfoQueryLimit,
		})
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	items := native.Findings
	if items == nil {
		items = []toolscontract.EntrypointFinding{}
	}
	truncation := toolscontract.QueryTruncation{Truncated: native.Truncated, ScannedNodes: native.ScannedNodes}
	if native.TruncationReason != "" {
		truncation.Reasons = []string{native.TruncationReason}
	}
	httpapi.WriteJSON(w, http.StatusOK, entrypointResponse{Items: items,
		Total: native.Total, TotalExact: native.TotalExact, ScannedNodes: native.ScannedNodes,
		Page: page, PageSize: pageSize, TotalPages: max(1, (native.Total+pageSize-1)/pageSize), Truncation: truncation})
}
