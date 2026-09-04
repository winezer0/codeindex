// Package projectquery derives deterministic project summaries from graph scopes.
package projectquery

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ErrInvalidScope reports incomplete or inconsistent persisted project scope metadata.
var ErrInvalidScope = errors.New("project query: invalid project scope")

// Project summarizes one indexed project boundary.
type Project struct {
	WorkspaceID, RepoPrefix, ScopeID, ProjectID string
	NodeCount, FileCount                        int
	Languages                                   []string
}

// List returns project summaries represented by the reader.
func List(ctx context.Context, reader graph_store.ContextQueryReader) ([]Project, error) {
	scopeReader, ok := reader.(graph_store.ContextProjectScopeReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	scopes, err := scopeReader.ListProjectScopesContext(ctx)
	if err != nil {
		return nil, err
	}
	projects := make(map[string]*Project)
	languages := make(map[string]map[string]struct{})
	for _, item := range scopes {
		if err := validateScope(item); err != nil {
			return nil, err
		}
		project := projects[item.ScopeID]
		if project == nil {
			project = &Project{WorkspaceID: item.WorkspaceID, RepoPrefix: item.RepoPrefix, ScopeID: item.ScopeID, ProjectID: item.ProjectID}
			projects[item.ScopeID], languages[item.ScopeID] = project, make(map[string]struct{})
		}
		project.NodeCount += item.NodeCount
		if item.Language != "" {
			languages[item.ScopeID][item.Language] = struct{}{}
		}
	}
	counts, err := fileCounts(ctx, reader, scopes)
	if err != nil {
		return nil, err
	}
	result := make([]Project, 0, len(projects))
	for key, project := range projects {
		project.FileCount = counts[key]
		for language := range languages[key] {
			project.Languages = append(project.Languages, language)
		}
		sort.Strings(project.Languages)
		result = append(result, *project)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].WorkspaceID != result[j].WorkspaceID {
			return result[i].WorkspaceID < result[j].WorkspaceID
		}
		if result[i].RepoPrefix != result[j].RepoPrefix {
			return result[i].RepoPrefix < result[j].RepoPrefix
		}
		if result[i].ProjectID != result[j].ProjectID {
			return result[i].ProjectID < result[j].ProjectID
		}
		return result[i].ScopeID < result[j].ScopeID
	})
	return result, nil
}

// validateScope verifies the complete project identity.
func validateScope(item graph_store.ProjectScope) error {
	if item.ProjectID == "" || item.ScopeID == "" {
		return ErrInvalidScope
	}
	if err := scope.ValidateCodeScope(scope.CodeScope{WorkspaceID: item.WorkspaceID, RepoPrefix: item.RepoPrefix, ProjectID: item.ProjectID, ScopeID: item.ScopeID}); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidScope, err)
	}
	return nil
}

// fileCounts counts file nodes for every requested scope.
func fileCounts(ctx context.Context, reader graph_store.ContextQueryReader, scopes []graph_store.ProjectScope) (map[string]int, error) {
	counts := make(map[string]int)
	if len(scopes) == 0 {
		return counts, nil
	}
	scopeIDs, seen := make([]string, 0, len(scopes)), make(map[string]struct{})
	for _, item := range scopes {
		if _, exists := seen[item.ScopeID]; !exists {
			seen[item.ScopeID] = struct{}{}
			scopeIDs = append(scopeIDs, item.ScopeID)
		}
	}
	var nodes []*basetypes.Node
	var err error
	if queryReader, ok := reader.(graph_store.ContextNodeQueryReader); ok {
		nodes, err = queryReader.QueryNodesContext(ctx, graph_store.NodeQuery{Kinds: []string{string(basetypes.KindFile)}, ScopeIDs: scopeIDs})
	} else {
		nodes, err = reader.AllNodesContext(ctx)
	}
	if err != nil {
		return nil, err
	}
	for _, node := range nodes {
		if node != nil && node.Kind == basetypes.KindFile {
			counts[node.ScopeID]++
		}
	}
	return counts, nil
}
