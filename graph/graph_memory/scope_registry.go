package graph_memory

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type scopeTuple struct {
	workspaceID, repoPrefix, projectID string
}

func (g *Graph) RegisterScopeContext(ctx context.Context, value scope.CodeScope) error {
	if err := mutationContext(ctx); err != nil {
		return err
	}
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	return g.registerScopeContext(ctx, value)
}

// registerScopeContext updates the registry while the caller holds the snapshot boundary.
func (g *Graph) registerScopeContext(ctx context.Context, value scope.CodeScope) error {
	if value.ScopeID == "" {
		return errors.New("scope ID is required")
	}
	if value.IdentityVersion == 0 {
		value.IdentityVersion = scope.IdentityVersion
	}
	if err := scope.ValidateCodeScope(value); err != nil {
		return err
	}
	g.scopesMu.Lock()
	tuple := scopeTuple{value.WorkspaceID, value.RepoPrefix, value.ProjectID}
	if existingID, ok := g.scopesByTuple[tuple]; ok && existingID != value.ScopeID {
		g.scopesMu.Unlock()
		return fmt.Errorf("scope tuple already registered as %q", existingID)
	}
	if existing, ok := g.scopes[value.ScopeID]; ok {
		if existing.WorkspaceID != value.WorkspaceID || existing.RepoPrefix != value.RepoPrefix || existing.ProjectID != value.ProjectID {
			g.scopesMu.Unlock()
			return fmt.Errorf("scope ID %q is registered for another identity tuple", value.ScopeID)
		}
		if value.RepoPrefix == "" {
			value.RepoPrefix = existing.RepoPrefix
		}
	}
	previous, known := g.scopes[value.ScopeID]
	g.scopes[value.ScopeID] = value
	g.scopesByTuple[tuple] = value.ScopeID
	if !known || previous != value {
		g.edgeMutGen.Add(1)
	}
	g.scopesMu.Unlock()
	return mutationContext(ctx)
}
func registerNodeScope(g *Graph, ctx context.Context, node *basetypes.Node) error {
	if node == nil || node.ScopeID == "" {
		return nil
	}
	return g.RegisterScopeContext(ctx, scope.CodeScope{
		WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
		ProjectID: node.ProjectID, ScopeID: node.ScopeID,
	})
}
func (g *Graph) validateNodesForWrite(nodes []*basetypes.Node) error {
	for i, node := range nodes {
		if node != nil {
			if err := graph_store.NormalizePersistedAccessScopes(node); err != nil {
				return fmt.Errorf("node %d: access boundaries: %w", i, err)
			}
			if err := graph_store.ValidatePersistedNode(node); err != nil && node.ScopeID != "" {
				return fmt.Errorf("node %d: %w", i, err)
			}
		}
		if err := graph_store.ValidateExternalNodeQualName(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
	}
	active := g.scopedMode()
	if !active {
		for _, node := range nodes {
			if node != nil && node.ScopeID != "" {
				active = true
				break
			}
		}
	}
	if !active {
		return nil
	}
	for i, node := range nodes {
		if node != nil && node.ScopeID == "" {
			return fmt.Errorf("node %d: scope ID is required once scoped graph writes begin", i)
		}
		if err := graph_store.ValidatePersistedNode(node); err != nil {
			return fmt.Errorf("node %d: %w", i, err)
		}
	}
	return nil
}
func (g *Graph) scopedMode() bool {
	g.scopesMu.RLock()
	active := len(g.scopes) > 0
	g.scopesMu.RUnlock()
	return active
}
func (g *Graph) GetScopeContext(ctx context.Context, scopeID string) (scope.CodeScope, bool, error) {
	if err := mutationContext(ctx); err != nil {
		return scope.CodeScope{}, false, err
	}
	g.scopesMu.RLock()
	value, ok := g.scopes[scopeID]
	g.scopesMu.RUnlock()
	return value, ok, mutationContext(ctx)
}
func (g *Graph) requireRegisteredScope(scopeID string) (scope.CodeScope, error) {
	if scopeID == "" {
		return scope.CodeScope{}, errors.New("scope ID is required")
	}
	g.scopesMu.RLock()
	value, ok := g.scopes[scopeID]
	g.scopesMu.RUnlock()
	if !ok {
		return scope.CodeScope{}, fmt.Errorf("scope %q is not registered", scopeID)
	}
	return value, nil
}
func (g *Graph) ListScopesContext(ctx context.Context, filter scope.ScopeFilter) ([]scope.CodeScope, error) {
	if err := mutationContext(ctx); err != nil {
		return nil, err
	}
	g.scopesMu.RLock()
	result := make([]scope.CodeScope, 0, len(g.scopes))
	for _, value := range g.scopes {
		if !scopeMatches(value, filter) {
			continue
		}
		result = append(result, value)
	}
	g.scopesMu.RUnlock()
	sort.Slice(result, func(i, j int) bool { return result[i].ScopeID < result[j].ScopeID })
	return result, mutationContext(ctx)
}
func scopeMatches(value scope.CodeScope, filter scope.ScopeFilter) bool {
	return (filter.WorkspaceID == "" || value.WorkspaceID == filter.WorkspaceID) &&
		(filter.RepoPrefix == "" || value.RepoPrefix == filter.RepoPrefix) &&
		(filter.ProjectID == "" || value.ProjectID == filter.ProjectID)
}
