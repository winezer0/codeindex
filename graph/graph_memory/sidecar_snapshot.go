package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graphsidecar"
	"github.com/winezer0/codeindex/scope"
)

// SidecarSnapshotContext returns a consistent copy of all in-memory auxiliary facts.
func (g *Graph) SidecarSnapshotContext(ctx context.Context) (graph_store.SidecarSnapshot, error) {
	if err := contextErr(ctx); err != nil {
		return graph_store.SidecarSnapshot{}, err
	}
	g.snapshotMu.Lock()
	defer g.snapshotMu.Unlock()
	result := graph_store.SidecarSnapshot{}
	scopes, err := g.ListScopesContext(ctx, scope.ScopeFilter{})
	if err != nil {
		return result, err
	}
	for _, codeScope := range scopes {
		if err := contextErr(ctx); err != nil {
			return graph_store.SidecarSnapshot{}, err
		}
		result.Churn = append(result.Churn, g.ChurnRows(codeScope.ScopeID)...)
		result.Coverage = append(result.Coverage, g.CoverageRows(codeScope.ScopeID)...)
		result.Releases = append(result.Releases, g.ReleaseRows(codeScope.ScopeID)...)
		result.Blame = append(result.Blame, g.BlameRows(codeScope.ScopeID)...)
	}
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
	if err := applyChurn(ctx, g, snapshot.Churn); err != nil {
		return err
	}
	if err := applyCoverage(ctx, g, snapshot.Coverage); err != nil {
		return err
	}
	if err := applyRelease(ctx, g, snapshot.Releases); err != nil {
		return err
	}
	return applyBlame(ctx, g, snapshot.Blame)
}

func applyChurn(ctx context.Context, g *Graph, rows []graphsidecar.Churn) error {
	byScope := make(map[string][]graphsidecar.Churn)
	for _, row := range rows {
		byScope[row.ScopeID] = append(byScope[row.ScopeID], row)
	}
	for scopeID, values := range byScope {
		if err := contextErr(ctx); err != nil {
			return err
		}
		if err := g.BulkSetChurn(scopeID, values); err != nil {
			return err
		}
	}
	return nil
}

func applyCoverage(ctx context.Context, g *Graph, rows []graphsidecar.Coverage) error {
	byScope := make(map[string][]graphsidecar.Coverage)
	for _, row := range rows {
		byScope[row.ScopeID] = append(byScope[row.ScopeID], row)
	}
	for scopeID, values := range byScope {
		if err := contextErr(ctx); err != nil {
			return err
		}
		if err := g.BulkSetCoverage(scopeID, values); err != nil {
			return err
		}
	}
	return nil
}

func applyRelease(ctx context.Context, g *Graph, rows []graphsidecar.Release) error {
	byScope := make(map[string][]graphsidecar.Release)
	for _, row := range rows {
		byScope[row.ScopeID] = append(byScope[row.ScopeID], row)
	}
	for scopeID, values := range byScope {
		if err := contextErr(ctx); err != nil {
			return err
		}
		if err := g.BulkSetReleases(scopeID, values); err != nil {
			return err
		}
	}
	return nil
}

func applyBlame(ctx context.Context, g *Graph, rows []graphsidecar.Blame) error {
	byScope := make(map[string][]graphsidecar.Blame)
	for _, row := range rows {
		byScope[row.ScopeID] = append(byScope[row.ScopeID], row)
	}
	for scopeID, values := range byScope {
		if err := contextErr(ctx); err != nil {
			return err
		}
		if err := g.BulkSetBlame(scopeID, values); err != nil {
			return err
		}
	}
	return nil
}
