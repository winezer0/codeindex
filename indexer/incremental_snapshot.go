package indexer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func filterIncrementalRefFacts(ctx context.Context, facts []graph_store.RefFact, stage *graph_memory.Graph, affected []string) ([]graph_store.RefFact, error) {
	if len(facts) == 0 {
		return nil, nil
	}
	paths := make(map[string]struct{}, len(affected))
	for _, file := range affected {
		paths[file] = struct{}{}
	}
	nodes, err := stage.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	fromIDs := make(map[string]struct{}, len(nodes))
	targetIDs := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		if node != nil {
			fromIDs[node.ID] = struct{}{}
			targetIDs[node.ID] = struct{}{}
		}
	}
	result := make([]graph_store.RefFact, 0, len(facts))
	for _, fact := range facts {
		if _, changed := paths[fact.FilePath]; changed {
			continue
		}
		if _, exists := fromIDs[fact.FromID]; !exists {
			continue
		}
		if isResolvedRefTarget(fact.ToID) {
			if _, exists := targetIDs[fact.ToID]; !exists {
				continue
			}
		}
		fact.Candidates = append([]string(nil), fact.Candidates...)
		result = append(result, fact)
	}
	return result, nil
}

func isResolvedRefTarget(targetID string) bool {
	if targetID == "" {
		return false
	}
	return basetypes.ParseToNode(targetID).IsResolved
}

func mergeIncrementalSidecars(ctx context.Context, stage *graph_memory.Graph, current, original graph_store.SidecarSnapshot, changed []string) (graph_store.SidecarSnapshot, error) {
	nodes, err := stage.AllNodesContext(ctx)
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
	for _, row := range original.Churn {
		if keepNode(row.NodeID) {
			preserved.Churn = append(preserved.Churn, row)
		}
	}
	for _, row := range original.Coverage {
		if keepNode(row.NodeID) {
			preserved.Coverage = append(preserved.Coverage, row)
		}
	}
	for _, row := range original.Releases {
		if keepNode(row.NodeID) {
			preserved.Releases = append(preserved.Releases, row)
		}
	}
	for _, row := range original.Blame {
		if keepNode(row.NodeID) {
			preserved.Blame = append(preserved.Blame, row)
		}
	}
	preserved.RefFacts, err = filterIncrementalRefFacts(ctx, original.RefFacts, stage, changed)
	if err != nil {
		return graph_store.SidecarSnapshot{}, err
	}
	return graph_store.SidecarSnapshot{
		ConstantValues: append(preserved.ConstantValues, current.ConstantValues...),
		RefFacts:       append(preserved.RefFacts, current.RefFacts...),
		Churn:          append(preserved.Churn, current.Churn...),
		Coverage:       append(preserved.Coverage, current.Coverage...),
		Releases:       append(preserved.Releases, current.Releases...),
		Blame:          append(preserved.Blame, current.Blame...),
	}, nil
}

func existingIncrementalFiles(root string, files []string) ([]string, error) {
	result := make([]string, 0, len(files))
	for _, file := range files {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(file)))
		if err == nil {
			result = append(result, file)
			continue
		}
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("stat %s: %w", file, err)
		}
	}
	return result, nil
}

func repositorySidecarSnapshot(ctx context.Context, stage *graph_memory.Graph, snapshot graph_store.SidecarSnapshot, workspaceID, repoPrefix string) (graph_store.SidecarSnapshot, error) {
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
	for _, row := range snapshot.RefFacts {
		if _, ok := allowed[row.ScopeID]; ok {
			result.RefFacts = append(result.RefFacts, row)
		}
	}
	for _, row := range snapshot.Churn {
		if _, ok := allowed[row.ScopeID]; ok {
			result.Churn = append(result.Churn, row)
		}
	}
	for _, row := range snapshot.Coverage {
		if _, ok := allowed[row.ScopeID]; ok {
			result.Coverage = append(result.Coverage, row)
		}
	}
	for _, row := range snapshot.Releases {
		if _, ok := allowed[row.ScopeID]; ok {
			result.Releases = append(result.Releases, row)
		}
	}
	for _, row := range snapshot.Blame {
		if _, ok := allowed[row.ScopeID]; ok {
			result.Blame = append(result.Blame, row)
		}
	}
	return result, nil
}
