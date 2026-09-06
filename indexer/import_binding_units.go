package indexer

import (
	"context"
	"path"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// persistImportBindingTargetUnits resolves unique project-local code units after graph construction.
func (idx *Indexer) persistImportBindingTargetUnits(ctx context.Context) error {
	reader, readable := idx.graph.(graph_store.ScopedImportBindingSnapshotReader)
	writer, writable := idx.graph.(graph_store.ScopedImportBindingWriter)
	if !readable || !writable {
		return nil
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, idx.graph)
	if err != nil {
		return err
	}
	scopes, err := incrementalScopes(ctx, idx)
	if err != nil {
		return err
	}
	for _, codeScope := range scopes {
		bindings, readErr := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if readErr != nil {
			return readErr
		}
		changed := make([]graph_store.ImportBinding, 0)
		for _, binding := range bindings {
			target := uniqueBindingTargetUnit(binding, nodes)
			if target == "" || target == binding.TargetUnitID {
				continue
			}
			binding.TargetUnitID = target
			binding.ResolutionState = basetypes.ResolutionResolved
			changed = append(changed, binding)
		}
		if len(changed) > 0 {
			if writeErr := writer.UpsertImportBindingsInScopeContext(ctx, changed); writeErr != nil {
				return writeErr
			}
		}
	}
	return nil
}

func uniqueBindingTargetUnit(binding graph_store.ImportBinding, nodes []*basetypes.Node) string {
	units := make(map[string]struct{})
	for _, node := range nodes {
		if !bindingTargetNodeMatches(binding, node) {
			continue
		}
		units[node.UnitID] = struct{}{}
		if len(units) > 1 {
			return ""
		}
	}
	for unitID := range units {
		return unitID
	}
	return ""
}

func bindingTargetNodeMatches(binding graph_store.ImportBinding, node *basetypes.Node) bool {
	if node == nil || node.UnitID == "" || node.ScopeID != binding.ScopeID || node.ProjectID != binding.ProjectID || node.Language != binding.Language {
		return false
	}
	importPath := strings.TrimPrefix(path.Clean(binding.ImportPath), "./")
	fileModule := strings.TrimPrefix(sourceModulePath(node.FilePath), "./")
	filePath := strings.TrimPrefix(path.Clean(node.FilePath), "./")
	dir := strings.TrimPrefix(path.Dir(node.FilePath), "./")
	pkg := strings.ReplaceAll(strings.TrimSpace(node.PkgName), ".", "/")
	logicalPath := strings.TrimPrefix(path.Clean(binding.UnitHint.LogicalPath), "./")
	if imported := strings.TrimSpace(binding.ImportedName); importBindingTargetsSymbol(binding.BindingKind) && imported != "" && imported != "*" && node.Name == imported {
		if logicalPath != "" {
			return logicalPath == pkg || logicalPath == fileModule || logicalPath == dir
		}
		return importPath == pkg+"/"+imported || strings.HasSuffix(importPath, "/"+pkg+"/"+imported)
	}
	if logicalPath != "" {
		return logicalPath == pkg || logicalPath == filePath || logicalPath == fileModule || logicalPath == dir
	}
	return importPath == filePath || importPath == fileModule || importPath == dir || strings.HasSuffix(importPath, "/"+filePath) || strings.HasSuffix(importPath, "/"+fileModule) || strings.HasSuffix(importPath, "/"+dir)
}

func importBindingTargetsSymbol(kind string) bool {
	return kind == basetypes.ImportBindingKindNamed || kind == basetypes.ImportBindingKindDefault || kind == basetypes.ImportBindingKindStaticMember
}
