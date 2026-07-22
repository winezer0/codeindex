package indexer

import (
	"fmt"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

var beforeAddBatchScopeCheck = func(result *basetypes.ExtractionResult, pc *basetypes.ParserContext) error {
	return nil
}

// validateScopedBeforeAddBatch validates that parser results carry indexing context before writing to the graph.
func validateScopedBeforeAddBatch(result *basetypes.ExtractionResult, pc *basetypes.ParserContext) error {
	if result == nil || pc == nil || pc.Workspace == nil {
		return nil
	}
	scope := expectedParserScope(pc.Workspace)
	nodeIDs := make(map[string]struct{}, len(result.Nodes))
	for i, node := range result.Nodes {
		if err := validateScopedNode(node, scope); err != nil {
			return fmt.Errorf("node[%d]: %w", i, err)
		}
		if node != nil && node.ID != "" {
			nodeIDs[node.ID] = struct{}{}
		}
	}
	for i, edge := range result.Edges {
		if err := validateScopedEdge(edge, scope, nodeIDs); err != nil {
			return fmt.Errorf("edge[%d]: %w", i, err)
		}
	}
	return nil
}

type parserScopeExpectation struct {
	repoPrefix  string
	workspaceID string
	projectID   string
}

func expectedParserScope(wc *basetypes.WorkspaceContext) parserScopeExpectation {
	return parserScopeExpectation{
		repoPrefix:  wc.RepoPrefix,
		workspaceID: wc.WorkspaceID,
		projectID:   wc.ProjectID,
	}
}

func validateScopedNode(node *basetypes.Node, scope parserScopeExpectation) error {
	if node == nil {
		return nil
	}
	if scope.repoPrefix != "" && node.RepoPrefix != scope.repoPrefix {
		return fmt.Errorf("repo_prefix = %q, want %q", node.RepoPrefix, scope.repoPrefix)
	}
	if scope.workspaceID != "" && node.WorkspaceID != scope.workspaceID {
		return fmt.Errorf("workspace_id = %q, want %q", node.WorkspaceID, scope.workspaceID)
	}
	if scope.projectID != "" && node.ProjectID != scope.projectID {
		return fmt.Errorf("project_id = %q, want %q", node.ProjectID, scope.projectID)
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

func validateScopedEdge(edge *basetypes.Edge, scope parserScopeExpectation, nodeIDs map[string]struct{}) error {
	if edge == nil {
		return nil
	}
	if edge.From != "" {
		if _, ok := nodeIDs[edge.From]; !ok {
			return fmt.Errorf("from %q is not a scoped node in current result", edge.From)
		}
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
	if scope.repoPrefix != "" && toNode.RepoPrefix != scope.repoPrefix {
		return fmt.Errorf("to.repo_prefix = %q, want %q", toNode.RepoPrefix, scope.repoPrefix)
	}
	if scope.workspaceID != "" && toNode.WorkspaceID != scope.workspaceID {
		return fmt.Errorf("to.workspace_id = %q, want %q", toNode.WorkspaceID, scope.workspaceID)
	}
	if scope.projectID != "" && toNode.ProjectID != scope.projectID {
		return fmt.Errorf("to.project_id = %q, want %q", toNode.ProjectID, scope.projectID)
	}
	return nil
}

func validateContextMeta(meta map[string]any, scope parserScopeExpectation) error {
	if scope.repoPrefix != "" && metaString(meta, basetypes.MetaRepoPrefix) != scope.repoPrefix {
		return fmt.Errorf("meta.repo_prefix = %q, want %q", metaString(meta, basetypes.MetaRepoPrefix), scope.repoPrefix)
	}
	if scope.workspaceID != "" && metaString(meta, basetypes.MetaWorkspaceID) != scope.workspaceID {
		return fmt.Errorf("meta.workspace_id = %q, want %q", metaString(meta, basetypes.MetaWorkspaceID), scope.workspaceID)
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
