package queryserv

import (
	"context"
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/graph/graphquery/projectquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const projectPackageFilterUnsupported = "%w: project counts do not support a package filter"

// QueryProjects reuses canonical persisted scope aggregation on the existing reader lease.
// Overlay nodes do not change persisted index counts or create indexed projects.
func (s *Service) QueryProjects(ctx context.Context, request toolscontract.ProjectCatalogRequest) (toolscontract.ProjectCatalogResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.ProjectCatalogResult{}, err
	}
	if request.Scope.Package != "" {
		return toolscontract.ProjectCatalogResult{}, fmt.Errorf(projectPackageFilterUnsupported, toolscontract.ErrInvalidCatalogQuery)
	}
	reader, ok := s.persistedStore.(projectquery.Reader)
	if !ok {
		return toolscontract.ProjectCatalogResult{}, toolscontract.ErrCapabilityUnavailable
	}
	projects, err := projectquery.List(ctx, reader)
	if err != nil {
		return toolscontract.ProjectCatalogResult{}, err
	}
	result := toolscontract.ProjectCatalogResult{SnapshotIdentity: identity, Projects: make([]toolscontract.IndexedProject, 0, len(projects))}
	for _, project := range projects {
		if !projectMatchesScope(project, request.Scope) {
			continue
		}
		result.Projects = append(result.Projects, toolscontract.IndexedProject{
			WorkspaceID: project.WorkspaceID, RepoPrefix: project.RepoPrefix,
			ScopeID: project.ScopeID, ProjectID: project.ProjectID,
			NodeCount: project.NodeCount, FileCount: project.FileCount, Languages: slices.Clone(project.Languages),
		})
	}
	return result, ctx.Err()
}

// projectMatchesScope applies identity and language filters without guessing project identity.
func projectMatchesScope(project projectquery.Project, filter toolscontract.ScopeFilter) bool {
	return (filter.WorkspaceID == "" || filter.WorkspaceID == project.WorkspaceID) &&
		(filter.RepoPrefix == "" || filter.RepoPrefix == project.RepoPrefix) &&
		(filter.ProjectID == "" || filter.ProjectID == project.ProjectID) &&
		(filter.ScopeID == "" || filter.ScopeID == project.ScopeID) &&
		(filter.Language == "" || slices.Contains(project.Languages, filter.Language))
}
