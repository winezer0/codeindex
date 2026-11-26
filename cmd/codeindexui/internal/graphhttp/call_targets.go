package graphhttp

import (
	"errors"
	"net/http"
	"strconv"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// callTargets serves one source-navigation lookup on the workbench's active snapshot.
func (s *handler) callTargets(w http.ResponseWriter, r *http.Request) {
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	query := r.URL.Query()
	file := query.Get("file")
	line, err := strconv.Atoi(query.Get("line"))
	if err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, codequery.ErrInvalidCallLocation)
		return
	}
	var column int
	if query.Has("column") {
		column, err = strconv.Atoi(query.Get("column"))
		if err != nil || column < 0 {
			httpapi.WriteError(w, http.StatusBadRequest, codequery.ErrInvalidCallLocation)
			return
		}
	}
	ctx, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	scope := httpapi.SymbolScope(r)
	var response toolscontract.CallTargetsResult
	err = s.state.WithConnectionService(ctx, func(service *codequery.Service, _ workspace.ProjectView) error {
		var err error
		response, err = service.CallTargets(ctx, toolscontract.CallLocation{File: file, Line: line, Column: column}, scope)
		return err
	})
	if errors.Is(err, codequery.ErrInvalidCallLocation) {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusServiceUnavailable, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, response)
}
