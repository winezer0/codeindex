package indexer

import (
	"fmt"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

var beforeAddBatchScopeCheck = validateScopedBeforeAddBatch

// validateScopedBeforeAddBatch validates that parser results carry indexing context before writing to the graph.
func validateScopedBeforeAddBatch(result *basetypes.ExtractionResult, pc *basetypes.ParserContext) error {
	if result == nil || pc == nil || pc.Workspace == nil {
		return nil
	}
	scope := expectedParserScope(pc.Workspace)
	for i, node := range result.Nodes {
		if err := validateScopedNode(node, scope); err != nil {
			return fmt.Errorf("node[%d]: %w", i, err)
		}
	}
	for i, edge := range result.Edges {
		if err := validateScopedEdge(edge, scope); err != nil {
			return fmt.Errorf("edge[%d]: %w", i, err)
		}
	}
	return nil
}

type parserScopeExpectation struct {
	repoPrefix   string
	workspaceID  string
	repositoryID string
	projectID    string
	scopeID      string
}

func expectedParserScope(wc *basetypes.WorkspaceContext) parserScopeExpectation {
	projectID := wc.ProjectID
	if projectID == "" {
		projectID = "."
	}
	return parserScopeExpectation{
		repoPrefix:   wc.RepoPrefix,
		workspaceID:  wc.WorkspaceID,
		repositoryID: wc.RepositoryID,
		projectID:    projectID,
		scopeID:      wc.ScopeID,
	}
}

func validateScopedNode(node *basetypes.Node, scope parserScopeExpectation) error {
	if node == nil {
		return nil
	}
	if scope.scopeID == "" {
		return fmt.Errorf("scope_id is required")
	}
	if node.ScopeID != scope.scopeID {
		return fmt.Errorf("scope_id = %q, want %q", node.ScopeID, scope.scopeID)
	}
	if scope.repoPrefix != "" && node.RepoPrefix != scope.repoPrefix {
		return fmt.Errorf("repo_prefix = %q, want %q", node.RepoPrefix, scope.repoPrefix)
	}
	if scope.workspaceID != "" && node.WorkspaceID != scope.workspaceID {
		return fmt.Errorf("workspace_id = %q, want %q", node.WorkspaceID, scope.workspaceID)
	}
	if scope.repositoryID != "" && node.RepositoryID != scope.repositoryID {
		return fmt.Errorf("repository_id = %q, want %q", node.RepositoryID, scope.repositoryID)
	}
	if scope.projectID != "" && node.ProjectID != scope.projectID {
		return fmt.Errorf("project_id = %q, want %q", node.ProjectID, scope.projectID)
	}
	if scope.scopeID != "" && node.ScopeID != scope.scopeID {
		return fmt.Errorf("scope_id = %q, want %q", node.ScopeID, scope.scopeID)
	}
	if err := validateCanonicalNodeID(node.ID, scope); err != nil {
		return err
	}
	return validateContextMeta(node.Meta, scope)
}

func validateCanonicalNodeID(id string, scope parserScopeExpectation) error {
	if !strings.HasPrefix(id, basetypes.ResolvedNodePrefix) && !strings.HasPrefix(id, basetypes.UnresolvedNodePrefix) {
		return nil
	}
	toNode := basetypes.ParseToNode(id)
	if toNode.ID == "" {
		return nil
	}
	return validateScopedToNode(toNode, scope)
}

func validateScopedEdge(edge *basetypes.Edge, scope parserScopeExpectation) error {
	if edge == nil {
		return nil
	}
	if err := validateContextMeta(edge.Meta, scope); err != nil {
		return err
	}
	if basetypes.IsExternalSource(edge.Source) || !basetypes.IsCanonicalUnresolvedTarget(edge.To) {
		return nil
	}
	toNode := basetypes.ParseToNode(edge.To)
	if toNode.ID == "" || toNode.IsResolved {
		return nil
	}
	return validateScopedToNode(toNode, scope)
}

func validateScopedToNode(toNode basetypes.ToNode, scope parserScopeExpectation) error {
	if scope.scopeID == "" {
		return fmt.Errorf("scope_id is required")
	}
	if toNode.ScopeID != scope.scopeID {
		return fmt.Errorf("to.scope_id = %q, want %q", toNode.ScopeID, scope.scopeID)
	}
	return nil
}

func validateContextMeta(meta map[string]any, scope parserScopeExpectation) error {
	if scope.scopeID == "" {
		return fmt.Errorf("scope_id is required")
	}
	if metaString(meta, basetypes.MetaScopeID) != scope.scopeID {
		return fmt.Errorf("meta.scope_id = %q, want %q", metaString(meta, basetypes.MetaScopeID), scope.scopeID)
	}
	if scope.repoPrefix != "" && metaString(meta, basetypes.MetaRepoPrefix) != scope.repoPrefix {
		return fmt.Errorf("meta.repo_prefix = %q, want %q", metaString(meta, basetypes.MetaRepoPrefix), scope.repoPrefix)
	}
	if scope.workspaceID != "" && metaString(meta, basetypes.MetaWorkspaceID) != scope.workspaceID {
		return fmt.Errorf("meta.workspace_id = %q, want %q", metaString(meta, basetypes.MetaWorkspaceID), scope.workspaceID)
	}
	if scope.repositoryID != "" && metaString(meta, basetypes.MetaRepositoryID) != scope.repositoryID {
		return fmt.Errorf("meta.repository_id = %q, want %q", metaString(meta, basetypes.MetaRepositoryID), scope.repositoryID)
	}
	if scope.projectID != "" && metaString(meta, basetypes.MetaProjectID) != scope.projectID {
		return fmt.Errorf("meta.project_id = %q, want %q", metaString(meta, basetypes.MetaProjectID), scope.projectID)
	}
	return nil
}

func metaString(meta map[string]any, key string) string {
	if meta == nil {
		return ""
	}
	value, _ := meta[key].(string)
	return value
}
