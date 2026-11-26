package graphhttp

import (
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

const (
	callTargetUnique     = "unique"
	callTargetAmbiguous  = "ambiguous"
	callTargetUnresolved = "unresolved"
	callTargetIncomplete = "incomplete"
)

var errInvalidCallLocation = errors.New("expected a repository-relative file, a positive line and an optional nonnegative column")

type callLocation struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column,omitempty"`
}

type callTarget struct {
	Call       callLocation `json:"call"`
	Definition callLocation `json:"definition"`
	Symbol     string       `json:"symbol"`
}

type callTargetsResponse struct {
	State   string       `json:"state"`
	Targets []callTarget `json:"targets"`
}

// callTargets serves one source-navigation lookup on the workbench's active snapshot.
func (s *handler) callTargets(w http.ResponseWriter, r *http.Request) {
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	query := r.URL.Query()
	file := path.Clean(strings.ReplaceAll(strings.TrimSpace(query.Get("file")), "\\", "/"))
	line, err := strconv.Atoi(query.Get("line"))
	if err != nil || line <= 0 || file == "." || !filepath.IsLocal(file) || strings.Contains(file, ":") {
		httpapi.WriteError(w, http.StatusBadRequest, errInvalidCallLocation)
		return
	}
	var column int
	if query.Has("column") {
		column, err = strconv.Atoi(query.Get("column"))
		if err != nil || column < 0 {
			httpapi.WriteError(w, http.StatusBadRequest, errInvalidCallLocation)
			return
		}
	}
	ctx, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	scope := httpapi.SymbolScope(r)
	var response callTargetsResponse
	err = s.state.WithConnectionService(ctx, func(service *codequery.Service, _ workspace.ProjectView) error {
		summary, err := service.GetFileSummary(ctx, toolscontract.FileSummaryRequest{
			FilePath: file, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID,
			RepoPrefix: scope.RepoPrefix, ScopeID: scope.ScopeID, Package: scope.Package, Language: scope.Language,
		})
		if err != nil {
			return err
		}
		matches := callEdgesAt(summary.Calls, callLocation{File: file, Line: line, Column: column})
		ids := make([]string, 0, len(matches))
		for _, edge := range matches {
			ids = append(ids, edge.To)
		}
		var nodes []toolscontract.NodeInfo
		if len(ids) > 0 {
			scope.Package = ""
			result, err := service.GetNodes(ctx, toolscontract.NodeBatchRequest{IDs: ids, Scope: scope})
			if err != nil {
				return err
			}
			nodes = result.Nodes
		}
		response = describeCallTargets(matches, nodes, summary.Truncated)
		return nil
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusServiceUnavailable, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, response)
}

// callEdgesAt retains separate call occurrences on the same line.
func callEdgesAt(edges []toolscontract.EdgeInfo, location callLocation) []toolscontract.EdgeInfo {
	var result []toolscontract.EdgeInfo
	for _, edge := range edges {
		if filepath.ToSlash(edge.SourceFile) == location.File && edge.Line == location.Line &&
			(location.Column == 0 || edge.SourceCol == location.Column) {
			result = append(result, edge)
		}
	}
	return result
}

// describeCallTargets preserves source occurrences and distinguishes incomplete results.
func describeCallTargets(edges []toolscontract.EdgeInfo, nodes []toolscontract.NodeInfo, truncated bool) callTargetsResponse {
	byID := make(map[string]toolscontract.NodeInfo, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	response := callTargetsResponse{State: callTargetUnresolved, Targets: []callTarget{}}
	seen := make(map[callTarget]bool)
	unresolved := false
	for _, edge := range edges {
		node := byID[edge.To]
		if node.FilePath == "" || node.StartLine <= 0 {
			unresolved = true
			continue
		}
		target := callTarget{
			Call:       callLocation{File: filepath.ToSlash(edge.SourceFile), Line: edge.Line, Column: edge.SourceCol},
			Definition: callLocation{File: filepath.ToSlash(node.FilePath), Line: node.StartLine, Column: node.StartCol},
			Symbol:     node.QualName,
		}
		if !seen[target] {
			seen[target] = true
			response.Targets = append(response.Targets, target)
		}
	}
	switch {
	case truncated || unresolved && len(response.Targets) > 0:
		response.State = callTargetIncomplete
	case len(response.Targets) > 1:
		response.State = callTargetAmbiguous
	case len(response.Targets) == 1:
		response.State = callTargetUnique
	}
	return response
}
