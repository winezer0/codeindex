package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// SidecarSnapshotContext returns a consistent copy of all in-memory auxiliary facts.
func (g *Graph) SidecarSnapshotContext(ctx context.Context) (graph_store.SidecarSnapshot, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.SidecarSnapshot{}, err
	}
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	result := graph_store.SidecarSnapshot{}
	g.constValuesMu.Lock()
	g.scopesMu.RLock()
	for key, value := range g.constValues {
		codeScope, ok := g.scopes[key.scopeID]
		if !ok {
			continue
		}
		result.ConstantValues = append(result.ConstantValues, graph_store.ConstantValueRow{
			WorkspaceID: codeScope.WorkspaceID,
			ScopeID:     key.scopeID,
			RepoPrefix:  codeScope.RepoPrefix,
			NodeID:      key.nodeID,
			FilePath:    value.filePath,
			Value:       value.value,
		})
	}
	g.scopesMu.RUnlock()
	g.constValuesMu.Unlock()
	return result, nil
}

// ApplySidecarSnapshotContext restores auxiliary facts into an isolated graph.
func (g *Graph) ApplySidecarSnapshotContext(ctx context.Context, snapshot graph_store.SidecarSnapshot) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	byScope := make(map[string][]graph_store.ConstantValueRow)
	for _, row := range snapshot.ConstantValues {
		byScope[row.ScopeID] = append(byScope[row.ScopeID], row)
	}
	for scopeID, rows := range byScope {
		if err := g.BulkSetConstantValuesContext(ctx, scopeID, rows); err != nil {
			return err
		}
	}
	return contextErr(ctx)
}
