package graphhttp

import (
	"net/http"
	"sort"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

type packageListResponse struct {
	Packages []string `json:"packages"`
}

// packageOptions returns the distinct package names available in the selected scope.
func (s *handler) packageOptions(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	request := toolscontract.NodeCatalogRequest{CatalogScope: requestCatalogScope(r)}
	request.Packages = nil
	var nodes []toolscontract.NodeInfo
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		nodes, _, err = collectCodeIndexNodes(queryContext, service, request, 0)
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}

	names := make(map[string]struct{})
	for _, node := range nodes {
		if node.Package != "" {
			names[node.Package] = struct{}{}
		}
	}
	packages := make([]string, 0, len(names))
	for name := range names {
		packages = append(packages, name)
	}
	sort.Strings(packages)
	httpapi.WriteJSON(w, http.StatusOK, packageListResponse{Packages: packages})
}
