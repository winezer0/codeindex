package importbinding

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// SnapshotReader combines graph and binding snapshot reads.
type SnapshotReader interface {
	// Import-target discovery runs inside fact snapshots, which intentionally expose
	// only immutable node reads plus the scoped binding snapshot.
	graph_store.ContextFactReader
	graph_store.ScopedImportBindingSnapshotReader
}

// ResolvedFileImport is a binding-derived source-to-target file relation.
type ResolvedFileImport struct {
	SourceFile string
	TargetFile string
}

// ListAllInObservedScopes reads bindings for every scope represented by File nodes.
func ListAllInObservedScopes(ctx context.Context, reader SnapshotReader) ([]graph_store.ImportBinding, error) {
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, reader, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	scopes := make(map[scope.CodeScope]struct{})
	for node := range nodes {
		if node == nil || node.ScopeID == "" {
			continue
		}
		codeScope := scope.CodeScope{WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID, ScopeID: node.ScopeID}
		scopes[codeScope] = struct{}{}
	}
	values := make([]scope.CodeScope, 0, len(scopes))
	for codeScope := range scopes {
		values = append(values, codeScope)
	}
	sort.Slice(values, func(i, j int) bool { return scopeOrderKey(values[i]) < scopeOrderKey(values[j]) })
	var bindings []graph_store.ImportBinding
	for _, codeScope := range values {
		rows, readErr := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if readErr != nil {
			return nil, readErr
		}
		bindings = append(bindings, rows...)
	}
	return bindings, nil
}

// ResolveFileImports maps uniquely owned binding target units to concrete files.
func ResolveFileImports(nodes []*basetypes.Node, bindings []graph_store.ImportBinding) []ResolvedFileImport {
	owners := make(map[scopedUnitKey][]string)
	for _, node := range nodes {
		if node != nil && node.Kind == basetypes.KindFile && node.UnitID != "" && node.FilePath != "" {
			key := scopedUnitKey{workspaceID: node.WorkspaceID, repoPrefix: node.RepoPrefix, projectID: node.ProjectID, scopeID: node.ScopeID, unitID: node.UnitID}
			owners[key] = append(owners[key], node.FilePath)
		}
	}
	seen := make(map[ResolvedFileImport]struct{})
	for _, binding := range bindings {
		key := scopedUnitKey{workspaceID: binding.WorkspaceID, repoPrefix: binding.RepoPrefix, projectID: binding.ProjectID, scopeID: binding.ScopeID, unitID: binding.TargetUnitID}
		files := owners[key]
		if binding.FilePath == "" || len(files) != 1 {
			continue
		}
		seen[ResolvedFileImport{SourceFile: binding.FilePath, TargetFile: files[0]}] = struct{}{}
	}
	result := make([]ResolvedFileImport, 0, len(seen))
	for relation := range seen {
		result = append(result, relation)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].SourceFile != result[j].SourceFile {
			return result[i].SourceFile < result[j].SourceFile
		}
		return result[i].TargetFile < result[j].TargetFile
	})
	return result
}

type scopedUnitKey struct {
	workspaceID string
	repoPrefix  string
	projectID   string
	scopeID     string
	unitID      string
}

func scopeOrderKey(value scope.CodeScope) string {
	return value.WorkspaceID + "\x00" + value.RepoPrefix + "\x00" + value.ProjectID + "\x00" + value.ScopeID
}
