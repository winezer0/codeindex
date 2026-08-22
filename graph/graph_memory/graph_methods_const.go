package graph_memory

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// BulkSetConstantValuesContext is the in-memory implementation of the cancellation-aware constant-data batch-write
// interface. Bulk-stores constant data (node ID -> literal value) for the specified scope;
// duplicate nodes overwrite existing data in place. An empty input performs no operation.
func (g *Graph) BulkSetConstantValuesContext(ctx context.Context, scopeID string, rows []graph_store.ConstantValueRow) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("constant values: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()
	if g.constValues == nil {
		g.constValues = make(map[scopedNodeKey]constValueEntry, len(rows))
	}
	for _, r := range rows {
		if r.NodeID == "" {
			continue
		}
		canonicalPath, err := scope.NormalizeRepositoryPath(r.FilePath)
		if err != nil {
			return err
		}
		g.constValues[newScopedNodeKey(scopeID, r.NodeID)] = constValueEntry{scopeID: scopeID, filePath: canonicalPath, value: r.Value}
	}
	return nil
}

// DeleteConstantValuesByFilesContext is the in-memory implementation of the cancellation-aware constant-data
// file-scoped delete interface. Batch-deletes all constant data for the specified files
// under the given scope. Used during file reindexing to ensure old constant data is
// fully cleaned up.
func (g *Graph) DeleteConstantValuesByFilesContext(ctx context.Context, scopeID string, files []string) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if err := contextErr(ctx); err != nil {
		return err
	}
	// Empty file list; return immediately without performing any operation
	if len(files) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("constant values: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return err
	}

	// Convert the file list to a set for faster lookup
	fileSet := make(map[string]struct{}, len(files))
	for _, f := range files {
		canonical, err := scope.NormalizeRepositoryPath(f)
		if err != nil {
			return err
		}
		fileSet[canonical] = struct{}{}
	}

	// Acquire the dedicated mutex for concurrency safety
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()

	// Iterate all constant data and delete entries matching the repo and file
	for key, entry := range g.constValues {
		// Skip data not belonging to the target scope
		if entry.scopeID != scopeID {
			continue
		}
		// Delete the constant record when the file matches
		if _, ok := fileSet[entry.filePath]; ok {
			delete(g.constValues, key)
		}
	}
	return nil
}

// ConstantValuesByNodeIDsContext is the in-memory implementation of the cancellation-aware constant-data query
// interface. Batch-queries constant values by node ID list; node IDs with no matching
// data are silently skipped. Always returns a non-nil map and never returns an error.
func (g *Graph) ConstantValuesByNodeIDsContext(ctx context.Context, scopeID string, nodeIDs []string) (map[string]string, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	// Pre-allocate result capacity based on the number of input IDs for memory efficiency
	out := make(map[string]string, len(nodeIDs))
	// Empty ID list; return the empty map immediately
	if len(nodeIDs) == 0 {
		return out, nil
	}
	if scopeID == "" {
		return nil, fmt.Errorf("constant values: scope ID is required")
	}
	if _, err := g.requireRegisteredScope(scopeID); err != nil {
		return nil, err
	}

	// Acquire the dedicated mutex for concurrency-safe reads
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()

	// Iterate node IDs and collect constant values
	for _, id := range nodeIDs {
		if entry, ok := g.constValues[newScopedNodeKey(scopeID, id)]; ok {
			out[id] = entry.value
		}
	}
	return out, nil
}
