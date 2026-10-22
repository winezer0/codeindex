package incremental

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// MergeSidecars preserves unchanged sidecar rows while publishing changed-file rows from a staged graph.
func MergeSidecars(ctx context.Context, stage *graph_memory.Graph, current, original graph_store.SidecarSnapshot, changed []string) (graph_store.SidecarSnapshot, error) {
	nodes, err := graph_store.ReadAllNodesStrict(ctx, stage)
	if err != nil {
		return graph_store.SidecarSnapshot{}, err
	}
	fileByNode := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if node != nil {
			fileByNode[node.ID] = node.FilePath
		}
	}
	changedFiles := make(map[string]struct{}, len(changed))
	for _, file := range changed {
		changedFiles[file] = struct{}{}
	}
	keepNode := func(nodeID string) bool {
		file, exists := fileByNode[nodeID]
		if !exists {
			return false
		}
		_, changed := changedFiles[file]
		return !changed
	}
	preserved := graph_store.SidecarSnapshot{}
	for _, row := range original.ConstantValues {
		if keepNode(row.NodeID) {
			preserved.ConstantValues = append(preserved.ConstantValues, row)
		}
	}
	return graph_store.SidecarSnapshot{
		ConstantValues: append(preserved.ConstantValues, current.ConstantValues...),
	}, nil
}

// RepositorySidecars filters sidecar rows to scopes belonging to one repository.
func RepositorySidecars(ctx context.Context, stage *graph_memory.Graph, snapshot graph_store.SidecarSnapshot, workspaceID, repoPrefix string) (graph_store.SidecarSnapshot, error) {
	result := graph_store.SidecarSnapshot{}
	scopes, err := stage.ListScopesContext(ctx, scope.ScopeFilter{WorkspaceID: workspaceID, RepoPrefix: repoPrefix})
	if err != nil {
		return result, err
	}
	allowed := make(map[string]struct{}, len(scopes))
	for _, codeScope := range scopes {
		allowed[codeScope.ScopeID] = struct{}{}
	}
	for _, row := range snapshot.ConstantValues {
		if _, ok := allowed[row.ScopeID]; ok {
			result.ConstantValues = append(result.ConstantValues, row)
		}
	}
	return result, nil
}
