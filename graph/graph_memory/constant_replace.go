package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// ReplaceConstantValuesContext atomically replaces every constant fact in one scope and file.
func (g *Graph) ReplaceConstantValuesContext(ctx context.Context, scopeID, file string, rows []graph_store.ConstantValueRow) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	file, err := scope.NormalizeRepositoryPath(file)
	if err != nil {
		return err
	}
	g.lockAllWrite()
	defer g.unlockAllWrite()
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
	if err := graph_store.ValidateConstantReplacementFile(file, canonical); err != nil {
		return err
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	g.constValuesMu.Lock()
	defer g.constValuesMu.Unlock()
	if g.constValues == nil {
		g.constValues = make(map[scopedNodeKey]constValueEntry)
	}
	for key, entry := range g.constValues {
		if entry.scopeID == scopeID && entry.filePath == file {
			delete(g.constValues, key)
		}
	}
	for _, row := range canonical {
		g.constValues[newScopedNodeKey(scopeID, row.NodeID)] = constValueEntry{scopeID: scopeID, filePath: file, value: row.Value}
	}
	g.edgeMutGen.Add(1)
	return nil
}
