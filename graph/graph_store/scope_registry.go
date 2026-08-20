package graph_store

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ScopeRegistry persists the canonical mapping from compact ScopeID to its
// human-readable workspace/repository/project coordinates.
type ScopeRegistry interface {
	RegisterScopeContext(context.Context, scope.CodeScope) error
	GetScopeContext(context.Context, string) (scope.CodeScope, bool, error)
	ListScopesContext(context.Context, scope.ScopeFilter) ([]scope.CodeScope, error)
}

// PopulateNodeScopeContext fills a synthesized node from the canonical scope registry.
// A fallback node may provide the same scope when the caller uses a scoped wrapper.
func PopulateNodeScopeContext(ctx context.Context, registry ScopeRegistry, node, fallback *basetypes.Node) error {
	if node == nil {
		return nil
	}
	if node.ScopeID == "" && fallback != nil {
		copyNodeScope(node, fallback)
	}
	if node.ScopeID == "" {
		return nil
	}

	if registry != nil {
		value, found, err := registry.GetScopeContext(ctx, node.ScopeID)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("scope %q is not registered", node.ScopeID)
		}
		if err := validateNodeScope(node, value); err != nil {
			return err
		}
		applyNodeScope(node, value)
		return nil
	}

	if fallback == nil || fallback.ScopeID != node.ScopeID {
		return fmt.Errorf("scope registry is required for scope %q", node.ScopeID)
	}
	value := scope.CodeScope{
		ScopeID: node.ScopeID, WorkspaceID: fallback.WorkspaceID,
		RepositoryID: fallback.RepositoryID, RepoPrefix: fallback.RepoPrefix,
		ProjectID: fallback.ProjectID,
	}
	if err := scope.ValidateCodeScope(value); err != nil {
		return err
	}
	if err := validateNodeScope(node, value); err != nil {
		return err
	}
	applyNodeScope(node, value)
	return nil
}

func validateNodeScope(node *basetypes.Node, value scope.CodeScope) error {
	if node.WorkspaceID != "" && node.WorkspaceID != value.WorkspaceID {
		return fmt.Errorf("node scope workspace %q conflicts with %q", node.WorkspaceID, value.WorkspaceID)
	}
	if node.RepositoryID != "" && node.RepositoryID != value.RepositoryID {
		return fmt.Errorf("node scope repository %q conflicts with %q", node.RepositoryID, value.RepositoryID)
	}
	if node.RepoPrefix != "" && node.RepoPrefix != value.RepoPrefix {
		return fmt.Errorf("node scope repo prefix %q conflicts with %q", node.RepoPrefix, value.RepoPrefix)
	}
	if node.ProjectID != "" && node.ProjectID != value.ProjectID {
		return fmt.Errorf("node scope project %q conflicts with %q", node.ProjectID, value.ProjectID)
	}
	return nil
}

func copyNodeScope(node, source *basetypes.Node) {
	node.ScopeID = source.ScopeID
	node.WorkspaceID = source.WorkspaceID
	node.RepositoryID = source.RepositoryID
	node.RepoPrefix = source.RepoPrefix
	node.ProjectID = source.ProjectID
}

func applyNodeScope(node *basetypes.Node, value scope.CodeScope) {
	node.ScopeID = value.ScopeID
	node.WorkspaceID = value.WorkspaceID
	node.RepositoryID = value.RepositoryID
	node.RepoPrefix = value.RepoPrefix
	node.ProjectID = value.ProjectID
}
