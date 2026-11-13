package graphhttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

const importBindingResponseMaxBytes = 8 << 20

type importBindingListResponse struct {
	Files         []toolscontract.ImportBindingFileGroup `json:"files"`
	TotalFiles    int                                    `json:"total_files"`
	TotalBindings int                                    `json:"total_bindings"`
	Page          int                                    `json:"page"`
	PageSize      int                                    `json:"page_size"`
	TotalPages    int                                    `json:"total_pages"`
}

// importBindingInfo returns all import bindings in the requested project scope.
func (s *handler) importBindingInfo(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	page := httpapi.QueryInt(r, "page", 1, 1, 100000)
	pageSize := httpapi.QueryInt(r, "page_size", 25, 1, 500)
	scope := httpapi.Scope(r)
	var pageResult toolscontract.ImportBindingPage
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		pageResult, err = service.QueryImportBindingPage(queryContext, toolscontract.ImportBindingQuery{WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, ScopeID: scope.ScopeID, Language: r.URL.Query().Get("language"), ImportPath: r.URL.Query().Get("package"), UnitID: r.URL.Query().Get("unit_id"), Limit: pageSize, Offset: (page - 1) * pageSize})
		return err
	})
	if errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		httpapi.WriteError(w, http.StatusConflict, errors.New(importIndexUnavailableMessage))
		return
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	totalPages := (pageResult.TotalFiles + pageSize - 1) / pageSize
	if totalPages == 0 {
		totalPages = 1
	}
	response := importBindingListResponse{Files: pageResult.Files, TotalFiles: pageResult.TotalFiles, TotalBindings: pageResult.TotalBindings, Page: page, PageSize: pageSize, TotalPages: totalPages}
	if err := validateImportBindingResponseSize(response, importBindingResponseMaxBytes); err != nil {
		httpapi.WriteError(w, http.StatusRequestEntityTooLarge, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, response)
}

// validateImportBindingResponseSize rejects responses that cannot be returned as one complete file page.
func validateImportBindingResponseSize(response importBindingListResponse, maximum int) error {
	encoded, err := json.Marshal(response)
	if err != nil {
		return fmt.Errorf("encode import binding response: %w", err)
	}
	if len(encoded) > maximum {
		return fmt.Errorf("import binding response exceeds the %d-byte limit; reduce the page size or narrow the filters", maximum)
	}
	return nil
}
