// Package importbinding queries source-file import bindings across graph scopes.
package importbinding

import (
	"context"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/batchquery"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/parser/contenthash"
)

// ImportedUnit groups one file's bindings by resolved or hinted code-unit identity.
type ImportedUnit struct {
	Identity         string
	UnitHint         basetypes.CodeUnitHint
	TargetUnitID     string
	CandidateUnitIDs []string
	ResolutionState  basetypes.ResolutionState
	BindingCount     int
	Bindings         []graph_store.ImportBinding
}

// ImportedFile groups one page of import bindings by source file and code unit.
type ImportedFile struct {
	Identity    string
	WorkspaceID string
	RepoPrefix  string
	ProjectID   string
	ScopeID     string
	FilePath    string
	Units       []ImportedUnit
}

// SortedBindings returns a detached slice in canonical source order without changing the input order.
// Nested binding fields remain read-only; public evidence projection detaches their slices.
func SortedBindings(bindings []graph_store.ImportBinding) []graph_store.ImportBinding {
	result := append([]graph_store.ImportBinding{}, bindings...)
	sortImportBindings(result)
	return result
}

// ListForFile returns deduplicated import bindings for every scope represented by filePath.
func ListForFile(ctx context.Context, reader interface {
	graph_store.ContextStructuredQueryReader
	graph_store.ScopedImportBindingReader
}, filePath string) ([]graph_store.ImportBinding, error) {
	canonical := canonicalPath(filePath)
	if canonical == "" {
		return nil, nil
	}
	nodes, err := batchquery.FileNodes(ctx, reader, canonical)
	if err != nil {
		return nil, err
	}
	type scopeKey struct{ workspace, repo, project, scope string }
	scopes := make(map[scopeKey]struct{})
	for _, node := range nodes {
		scopes[scopeKey{node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID}] = struct{}{}
	}
	result := make([]graph_store.ImportBinding, 0)
	seen := make(map[string]struct{})
	for current := range scopes {
		if current.scope == "" {
			continue
		}
		items, err := ListForFileInScope(ctx, reader, scope.CodeScope{
			WorkspaceID: current.workspace, RepoPrefix: current.repo, ProjectID: current.project, ScopeID: current.scope,
		}, canonical)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			key := importBindingIdentity(item)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, item)
		}
	}
	sortImportBindings(result)
	return result, nil
}

// ListForFileInScope returns import bindings for one canonical project scope.
func ListForFileInScope(ctx context.Context, reader interface {
	ListImportBindingsInScopeContext(context.Context, scope.CodeScope, string) ([]graph_store.ImportBinding, error)
}, codeScope scope.CodeScope, filePath string) ([]graph_store.ImportBinding, error) {
	canonical := canonicalPath(filePath)
	if canonical == "" || codeScope.ScopeID == "" {
		return nil, nil
	}
	items, err := reader.ListImportBindingsInScopeContext(ctx, codeScope, canonical)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].FilePath = canonicalPath(items[index].FilePath)
	}
	sortImportBindings(items)
	return items, nil
}

// ListImportedUnitsForFile returns stable code-unit groups imported by one scoped file.
func ListImportedUnitsForFile(ctx context.Context, reader graph_store.ScopedImportBindingReader, codeScope scope.CodeScope, filePath string) ([]ImportedUnit, error) {
	bindings, err := ListForFileInScope(ctx, reader, codeScope, filePath)
	if err != nil {
		return nil, err
	}
	files := GroupBindingsByFile(bindings)
	if len(files) == 0 {
		return nil, nil
	}
	return files[0].Units, nil
}

// GroupBindingsByFile provides the canonical file and code-unit grouping policy.
func GroupBindingsByFile(bindings []graph_store.ImportBinding) []ImportedFile {
	files := make([]ImportedFile, 0)
	filePositions := make(map[string]int)
	unitPositions := make(map[string]map[string]int)
	for _, binding := range bindings {
		binding.FilePath = canonicalPath(binding.FilePath)
		fileKey := strings.Join([]string{binding.WorkspaceID, binding.RepoPrefix, binding.ProjectID, binding.ScopeID, binding.FilePath}, "\x00")
		filePosition, exists := filePositions[fileKey]
		if !exists {
			filePosition = len(files)
			filePositions[fileKey] = filePosition
			unitPositions[fileKey] = make(map[string]int)
			files = append(files, ImportedFile{Identity: stableIdentity(fileKey), WorkspaceID: binding.WorkspaceID, RepoPrefix: binding.RepoPrefix, ProjectID: binding.ProjectID, ScopeID: binding.ScopeID, FilePath: binding.FilePath})
		}
		key, candidates := importedUnitIdentity(binding)
		unitPosition, exists := unitPositions[fileKey][key]
		if !exists {
			unitPosition = len(files[filePosition].Units)
			unitPositions[fileKey][key] = unitPosition
			files[filePosition].Units = append(files[filePosition].Units, ImportedUnit{Identity: key, UnitHint: binding.UnitHint, TargetUnitID: binding.TargetUnitID, CandidateUnitIDs: candidates, ResolutionState: binding.ResolutionState})
		}
		files[filePosition].Units[unitPosition].Bindings = append(files[filePosition].Units[unitPosition].Bindings, binding)
		files[filePosition].Units[unitPosition].BindingCount++
	}
	return files
}

// FindSymbolsInUnit returns all nodes owned by one code unit inside a scope.
func FindSymbolsInUnit(ctx context.Context, reader graph_store.ContextNodeQueryReader, codeScope scope.CodeScope, unitID string) ([]*basetypes.Node, error) {
	if strings.TrimSpace(codeScope.ScopeID) == "" || strings.TrimSpace(unitID) == "" {
		return nil, nil
	}
	nodes, err := reader.QueryNodesContext(ctx, graph_store.NodeQuery{ScopeIDs: []string{codeScope.ScopeID}, ProjectIDs: []string{codeScope.ProjectID}, UnitIDs: []string{unitID}})
	if err != nil {
		return nil, err
	}
	result := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if node != nil {
			result = append(result, node)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].FilePath != result[j].FilePath {
			return result[i].FilePath < result[j].FilePath
		}
		if result[i].StartLine != result[j].StartLine {
			return result[i].StartLine < result[j].StartLine
		}
		return result[i].ID < result[j].ID
	})
	return result, nil
}

// importedUnitIdentity returns the deterministic identity and normalized candidates for one binding.
func importedUnitIdentity(binding graph_store.ImportBinding) (string, []string) {
	state := fmt.Sprint(binding.ResolutionState)
	candidates := sortedUniqueStrings(binding.CandidateUnitIDs)
	var raw string
	if binding.TargetUnitID != "" {
		raw = strings.Join([]string{"target", binding.TargetUnitID, state}, "\x00")
	} else if len(candidates) > 0 {
		raw = strings.Join([]string{"candidates", strings.Join(candidates, "\x00"), state}, "\x00")
	} else {
		raw = strings.Join([]string{"hint", binding.Language, binding.UnitHint.UnitKind, binding.UnitHint.ModuleID, binding.UnitHint.LogicalPath, binding.ImportPath, state}, "\x00")
	}
	return stableIdentity(raw), candidates
}

// stableIdentity returns an opaque JSON-safe identity for one canonical grouping key.
func stableIdentity(value string) string {
	digest := contenthash.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func sortedUniqueStrings(values []string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	write := 0
	for _, value := range result {
		if write == 0 || result[write-1] != value {
			result[write] = value
			write++
		}
	}
	return result[:write]
}

// importBindingIdentity returns the complete cross-scope occurrence identity.
func importBindingIdentity(item graph_store.ImportBinding) string {
	return strings.Join([]string{
		item.WorkspaceID, item.ScopeID, item.RepoPrefix, item.ProjectID, item.FilePath,
		item.LocalName, item.ImportedName, item.ImportPath, item.BindingKind,
		fmt.Sprint(item.StartLine), fmt.Sprint(item.StartCol), fmt.Sprint(item.BindingOrdinal),
	}, "\x00")
}

// sortImportBindings orders bindings by their stable source occurrence.
func sortImportBindings(result []graph_store.ImportBinding) {
	sort.Slice(result, func(i, j int) bool {
		if result[i].FilePath != result[j].FilePath {
			return result[i].FilePath < result[j].FilePath
		}
		for _, dimension := range [][2]string{
			{result[i].WorkspaceID, result[j].WorkspaceID}, {result[i].RepoPrefix, result[j].RepoPrefix},
			{result[i].ProjectID, result[j].ProjectID}, {result[i].ScopeID, result[j].ScopeID},
		} {
			if dimension[0] != dimension[1] {
				return dimension[0] < dimension[1]
			}
		}
		if result[i].StartLine != result[j].StartLine {
			return result[i].StartLine < result[j].StartLine
		}
		if result[i].StartCol != result[j].StartCol {
			return result[i].StartCol < result[j].StartCol
		}
		if result[i].BindingOrdinal != result[j].BindingOrdinal {
			return result[i].BindingOrdinal < result[j].BindingOrdinal
		}
		if result[i].LocalName != result[j].LocalName {
			return result[i].LocalName < result[j].LocalName
		}
		return result[i].ImportPath < result[j].ImportPath
	})
}

// canonicalPath normalizes graph paths to slash-separated form.
func canonicalPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if value == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(value))
}
