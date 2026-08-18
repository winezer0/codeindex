package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// BulkSetConstantValuesContext is the in-memory implementation of the cancellation-aware constant-data batch-write
// interface. Bulk-stores constant data (node ID -> literal value) for the specified repo;
// duplicate nodes overwrite existing data in place. An empty input performs no operation.
func (g *Graph) BulkSetConstantValuesContext(ctx context.Context, repoPrefix string, rows []graph_store.ConstantValueRow) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()
	if g.constValues == nil {
		g.constValues = make(map[string]constValueEntry, len(rows))
	}
	for _, r := range rows {
		if r.NodeID == "" {
			continue
		}
		g.constValues[r.NodeID] = constValueEntry{repoPrefix: repoPrefix, filePath: r.FilePath, value: r.Value}
	}
	return nil
}

// DeleteConstantValuesByFilesContext is the in-memory implementation of the cancellation-aware constant-data
// file-scoped delete interface. Batch-deletes all constant data for the specified files
// under the given repo prefix. Used during file reindexing to ensure old constant data is
// fully cleaned up.
func (g *Graph) DeleteConstantValuesByFilesContext(ctx context.Context, repoPrefix string, files []string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	// Empty file list; return immediately without performing any operation
	if len(files) == 0 {
		return nil
	}

	// Convert the file list to a set for faster lookup
	fileSet := make(map[string]struct{}, len(files))
	for _, f := range files {
		fileSet[f] = struct{}{}
	}

	// Acquire the dedicated mutex for concurrency safety
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()

	// Iterate all constant data and delete entries matching the repo and file
	for id, entry := range g.constValues {
		// Skip data not belonging to the target repo
		if entry.repoPrefix != repoPrefix {
			continue
		}
		// Delete the constant record when the file matches
		if _, ok := fileSet[entry.filePath]; ok {
			delete(g.constValues, id)
		}
	}
	return nil
}

// ConstantValuesByNodeIDsContext is the in-memory implementation of the cancellation-aware constant-data query
// interface. Batch-queries constant values by node ID list; node IDs with no matching
// data are silently skipped. Always returns a non-nil map and never returns an error.
func (g *Graph) ConstantValuesByNodeIDsContext(ctx context.Context, nodeIDs []string) (map[string]string, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	// Pre-allocate result capacity based on the number of input IDs for memory efficiency
	out := make(map[string]string, len(nodeIDs))
	// Empty ID list; return the empty map immediately
	if len(nodeIDs) == 0 {
		return out, nil
	}

	// Acquire the dedicated mutex for concurrency-safe reads
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()

	// Iterate node IDs and collect constant values
	for _, id := range nodeIDs {
		if entry, ok := g.constValues[id]; ok {
			out[id] = entry.value
		}
	}
	return out, nil
}
