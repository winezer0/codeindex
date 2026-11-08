package queryserv

import (
	"context"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const invalidImportPage = "%w: import page requires a limit from 1 to 500, a nonnegative offset and no file filter"

// QueryImportBindings reads persisted bindings; enriched graph relations are not import declarations.
func (s *Service) QueryImportBindings(ctx context.Context, request toolscontract.ImportBindingQuery) (toolscontract.ImportBindingResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.ImportBindingResult{}, err
	}
	reader, ok := s.persistedStore.(graph_store.ContextStructuredQueryReader)
	if !ok {
		return toolscontract.ImportBindingResult{}, toolscontract.ErrCapabilityUnavailable
	}
	var bindings []graph_store.ImportBinding
	if err := readImportBindings(ctx, reader, request, &bindings); err != nil {
		return toolscontract.ImportBindingResult{}, err
	}
	result := toolscontract.ImportBindingResult{SnapshotIdentity: identity, Bindings: make([]toolscontract.ImportBinding, 0, len(bindings))}
	for _, item := range importbinding.SortedBindings(bindings) {
		if importBindingMatchesQuery(item, request) && importBindingMatchesPageQuery(item, request) {
			result.Bindings = append(result.Bindings, queryprojection.ImportBindingFromStored(item))
		}
	}
	return result, ctx.Err()
}

// QueryImportBindingPage returns complete file groups with scoped backend pushdown when available.
func (s *Service) QueryImportBindingPage(ctx context.Context, request toolscontract.ImportBindingQuery) (toolscontract.ImportBindingPage, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.ImportBindingPage{}, err
	}
	if request.Limit <= 0 || request.Limit > toolscontract.MaxImportFilePageLimit || request.Offset < 0 || strings.TrimSpace(request.FilePath) != "" {
		return toolscontract.ImportBindingPage{}, fmt.Errorf(invalidImportPage, toolscontract.ErrInvalidCatalogQuery)
	}
	if strings.TrimSpace(request.ScopeID) != "" {
		reader, ok := s.persistedStore.(graph_store.ScopedImportBindingPageReader)
		if !ok {
			return toolscontract.ImportBindingPage{}, toolscontract.ErrCapabilityUnavailable
		}
		page, err := reader.ListImportBindingsPageInScopeContext(ctx, scope.CodeScope{WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: request.ProjectID, ScopeID: request.ScopeID}, graph_store.ImportBindingPageQuery{Language: request.Language, ImportPath: request.ImportPath, UnitID: request.UnitID, Limit: request.Limit, Offset: request.Offset})
		if err != nil {
			return toolscontract.ImportBindingPage{}, err
		}
		return toolscontract.ImportBindingPage{SnapshotIdentity: identity, Files: queryprojection.ImportFiles(importbinding.GroupBindingsByFile(importbinding.SortedBindings(page.Items))), TotalFiles: page.TotalFiles, TotalBindings: page.TotalBindings}, ctx.Err()
	}
	reader, ok := s.persistedStore.(graph_store.ContextStructuredQueryReader)
	if !ok {
		return toolscontract.ImportBindingPage{}, toolscontract.ErrCapabilityUnavailable
	}
	var bindings []graph_store.ImportBinding
	if err := readImportBindings(ctx, reader, request, &bindings); err != nil {
		return toolscontract.ImportBindingPage{}, err
	}
	filtered := make([]graph_store.ImportBinding, 0, len(bindings))
	for _, item := range bindings {
		if importBindingMatchesPageQuery(item, request) {
			filtered = append(filtered, item)
		}
	}
	files := importbinding.GroupBindingsByFile(importbinding.SortedBindings(filtered))
	start := min(request.Offset, len(files))
	end := start + min(request.Limit, len(files)-start)
	return toolscontract.ImportBindingPage{SnapshotIdentity: identity, Files: queryprojection.ImportFiles(files[start:end]), TotalFiles: len(files), TotalBindings: len(filtered)}, ctx.Err()
}

// readImportBindings selects persisted bindings using canonical file and scope readers.
func readImportBindings(ctx context.Context, reader graph_store.ContextStructuredQueryReader, query toolscontract.ImportBindingQuery, result *[]graph_store.ImportBinding) error {
	if strings.TrimSpace(query.FilePath) != "" {
		bindingReader, ok := reader.(interface {
			graph_store.ContextStructuredQueryReader
			graph_store.ScopedImportBindingReader
		})
		if !ok {
			return toolscontract.ErrCapabilityUnavailable
		}
		if query.ScopeID != "" {
			items, err := importbinding.ListForFileInScope(ctx, bindingReader, scope.CodeScope{WorkspaceID: query.WorkspaceID, RepoPrefix: query.RepoPrefix, ProjectID: query.ProjectID, ScopeID: query.ScopeID}, query.FilePath)
			*result = items
			return err
		}
		items, err := importbinding.ListForFile(ctx, bindingReader, query.FilePath)
		*result = items
		return err
	}
	snapshotReader, ok := reader.(graph_store.ScopedImportBindingSnapshotReader)
	if !ok {
		return toolscontract.ErrCapabilityUnavailable
	}
	if query.ScopeID != "" {
		items, err := snapshotReader.ListAllImportBindingsInScopeContext(ctx, scope.CodeScope{WorkspaceID: query.WorkspaceID, RepoPrefix: query.RepoPrefix, ProjectID: query.ProjectID, ScopeID: query.ScopeID})
		*result = items
		return err
	}
	projectReader, ok := reader.(graph_store.ContextProjectScopeReader)
	if !ok {
		return toolscontract.ErrCapabilityUnavailable
	}
	projects, err := projectReader.ListProjectScopesContext(ctx)
	if err != nil {
		return err
	}
	visitedScopes := make(map[string]struct{}, len(projects))
	for _, project := range projects {
		if !importBindingScopeMatches(project, query) {
			continue
		}
		scopeKey := strings.Join([]string{project.WorkspaceID, project.RepoPrefix, project.ProjectID, project.ScopeID}, "\x00")
		if _, exists := visitedScopes[scopeKey]; exists {
			continue
		}
		visitedScopes[scopeKey] = struct{}{}
		items, readErr := snapshotReader.ListAllImportBindingsInScopeContext(ctx, scope.CodeScope{WorkspaceID: project.WorkspaceID, RepoPrefix: project.RepoPrefix, ProjectID: project.ProjectID, ScopeID: project.ScopeID})
		if readErr != nil {
			return readErr
		}
		*result = append(*result, items...)
	}
	return nil
}

// importBindingScopeMatches checks structured project dimensions before loading bindings.
func importBindingScopeMatches(project graph_store.ProjectScope, query toolscontract.ImportBindingQuery) bool {
	return importBindingScopeMatchesValues(project.WorkspaceID, project.RepoPrefix, project.ProjectID, query)
}

// importBindingMatchesPageQuery applies language, import-path and possible target-unit constraints.
func importBindingMatchesPageQuery(item graph_store.ImportBinding, query toolscontract.ImportBindingQuery) bool {
	if !importBindingScopeMatchesValues(item.WorkspaceID, item.RepoPrefix, item.ProjectID, query) {
		return false
	}
	if value := strings.TrimSpace(query.Language); value != "" && item.Language != value {
		return false
	}
	if value := strings.TrimSpace(query.ImportPath); value != "" && !strings.Contains(strings.ToLower(item.ImportPath), strings.ToLower(value)) {
		return false
	}
	if value := strings.TrimSpace(query.UnitID); value != "" && item.TargetUnitID != value && !containsImportBindingCandidate(item.CandidateUnitIDs, value) {
		return false
	}
	return true
}

// importBindingScopeMatchesValues matches optional project identity dimensions.
func importBindingScopeMatchesValues(workspaceID, repoPrefix, projectID string, query toolscontract.ImportBindingQuery) bool {
	return (query.WorkspaceID == "" || workspaceID == query.WorkspaceID) &&
		(query.RepoPrefix == "" || repoPrefix == query.RepoPrefix) &&
		(query.ProjectID == "" || projectID == query.ProjectID)
}

// containsImportBindingCandidate tests a possible unit identity without promoting it to an exact target.
func containsImportBindingCandidate(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// importBindingMatchesQuery applies optional scope filters to cross-scope results.
func importBindingMatchesQuery(item graph_store.ImportBinding, query toolscontract.ImportBindingQuery) bool {
	return (query.WorkspaceID == "" || item.WorkspaceID == query.WorkspaceID) &&
		(query.RepoPrefix == "" || item.RepoPrefix == query.RepoPrefix) &&
		(query.ProjectID == "" || item.ProjectID == query.ProjectID) &&
		(query.ScopeID == "" || item.ScopeID == query.ScopeID)
}
