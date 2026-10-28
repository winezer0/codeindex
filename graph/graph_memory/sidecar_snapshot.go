package graph_memory

import (
	"context"
	"github.com/winezer0/parser/basetypes"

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
	g.lockAllWrite()
	defer g.unlockAllWrite()
	byScope := make(map[string][]graph_store.ConstantValueRow)
	for _, row := range snapshot.ConstantValues {
		byScope[row.ScopeID] = append(byScope[row.ScopeID], row)
	}
	validated := make([]graph_store.ConstantValueRow, 0, len(snapshot.ConstantValues))
	for scopeID, rows := range byScope {
		if _, err := g.requireRegisteredScope(scopeID); err != nil {
			return err
		}
		nodes := make(map[string]*basetypes.Node, len(rows))
		for _, row := range rows {
			nodes[row.NodeID] = g.shardFor(row.NodeID).nodes[row.NodeID]
		}
		canonical, err := graph_store.NormalizeConstantValues(scopeID, rows, nodes)
		if err != nil {
			return err
		}
		validated = append(validated, canonical...)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()
	if g.constValues == nil {
		g.constValues = make(map[scopedNodeKey]constValueEntry)
	}
	for _, row := range validated {
		g.constValues[newScopedNodeKey(row.ScopeID, row.NodeID)] = constValueEntry{scopeID: row.ScopeID, filePath: row.FilePath, value: row.Value}
	}
	if len(validated) > 0 {
		g.edgeMutGen.Add(1)
	}
	return nil
}
