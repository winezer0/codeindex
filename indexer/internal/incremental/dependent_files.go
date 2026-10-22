package incremental

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/scope"
)

type packageKey struct {
	scopeID, projectID, language, packageName string
	unitID                                    string
}

// PackageDependents maps files to other files in the same scoped package.
func PackageDependents(ctx context.Context, reader graph_store.ContextReader, paths []string, query graph_store.NodeQuery) (map[string][]string, error) {
	nodes, err := PackageNodes(ctx, reader, query)
	if err != nil {
		return nil, err
	}
	filesByPackage := make(map[packageKey]map[string]struct{})
	packagesByFile := make(map[string]map[packageKey]struct{})
	for _, node := range nodes {
		if node == nil || node.FilePath == "" || node.PkgName == "" && node.UnitID == "" || node.ScopeID == "" {
			continue
		}
		file, err := scope.NormalizeRepositoryPath(node.FilePath)
		if err != nil {
			return nil, err
		}
		key := packageKey{scopeID: node.ScopeID, projectID: node.ProjectID, language: node.Language, packageName: node.PkgName}
		if node.PkgName == "" {
			// An explicit code-unit identity also proves membership in an unnamed namespace.
			key.unitID = node.UnitID
		}
		if filesByPackage[key] == nil {
			filesByPackage[key] = make(map[string]struct{})
		}
		filesByPackage[key][file] = struct{}{}
		if packagesByFile[file] == nil {
			packagesByFile[file] = make(map[packageKey]struct{})
		}
		packagesByFile[file][key] = struct{}{}
	}
	result := make(map[string][]string)
	for _, file := range paths {
		seen := make(map[string]struct{})
		for key := range packagesByFile[file] {
			for dependent := range filesByPackage[key] {
				if dependent != file {
					seen[dependent] = struct{}{}
				}
			}
		}
		for dependent := range seen {
			result[file] = append(result[file], dependent)
		}
		sort.Strings(result[file])
	}
	return result, nil
}

// CandidateDependents maps changed target files to sources retaining them as
// unresolved candidate evidence.
func CandidateDependents(ctx context.Context, reader graph_store.ContextReader, paths []string) (map[string][]string, error) {
	if ctx == nil {
		return nil, graph_store.ErrNilContext
	}
	targetIDs := make(map[string]string)
	for _, file := range paths {
		nodes, err := graph_store.ReadFileNodesStrict(ctx, reader, file)
		if err != nil {
			return nil, err
		}
		for _, node := range nodes {
			if node == nil || node.ID == "" || node.FilePath == "" {
				continue
			}
			normalized, err := scope.NormalizeRepositoryPath(node.FilePath)
			if err != nil {
				return nil, err
			}
			if _, exists := targetIDs[node.ID]; !exists {
				targetIDs[node.ID] = normalized
			}
		}
	}
	result := make(map[string][]string)
	if len(targetIDs) == 0 {
		return result, nil
	}
	edges, err := graph_store.ReadEdgesWithUnresolvedTargetStrict(ctx, reader)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]map[string]struct{})
	for edge := range edges {
		if edge == nil || edge.SourceFile == "" {
			continue
		}
		source, err := scope.NormalizeRepositoryPath(edge.SourceFile)
		if err != nil {
			return nil, err
		}
		for _, candidateID := range traverse.CandidateNodeIDsFromEdge(edge) {
			targetFile, ok := targetIDs[candidateID]
			if !ok || source == targetFile {
				continue
			}
			if seen[targetFile] == nil {
				seen[targetFile] = make(map[string]struct{})
			}
			if _, exists := seen[targetFile][source]; exists {
				continue
			}
			seen[targetFile][source] = struct{}{}
			result[targetFile] = append(result[targetFile], source)
		}
	}
	for target := range result {
		sort.Strings(result[target])
	}
	return result, nil
}
