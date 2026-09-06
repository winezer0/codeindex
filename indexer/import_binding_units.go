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
			target, state := bindingTargetUnit(binding, nodes)
			if target == "" && binding.TargetUnitID == "" && binding.ModuleClass != basetypes.ModuleLocalProject {
				continue
			}
			if target == binding.TargetUnitID && state == binding.ResolutionState {
				continue
			}
			binding.TargetUnitID = target
			binding.ResolutionState = state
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
	target, state := bindingTargetUnit(binding, nodes)
	if state != basetypes.ResolutionResolved {
		return ""
	}
	return target
}

func bindingTargetUnit(binding graph_store.ImportBinding, nodes []*basetypes.Node) (string, basetypes.ResolutionState) {
	units := make(map[string]struct{})
	for _, node := range nodes {
		if !bindingTargetNodeMatches(binding, node) {
			continue
		}
		units[node.UnitID] = struct{}{}
		if len(units) > 1 {
			return "", basetypes.ResolutionAmbiguous
		}
	}
	for unitID := range units {
		return unitID, basetypes.ResolutionResolved
	}
	return "", basetypes.ResolutionUnresolved
}

func bindingTargetNodeMatches(binding graph_store.ImportBinding, node *basetypes.Node) bool {
	if node == nil || node.UnitID == "" || node.ScopeID != binding.ScopeID || node.ProjectID != binding.ProjectID || basetypes.CodeUnitLanguageFamily(node.Language) != basetypes.CodeUnitLanguageFamily(binding.Language) {
		return false
	}
	if binding.UnitHint.UnitKind != "" && node.UnitKind != binding.UnitHint.UnitKind {
		return false
	}
	importPath := strings.TrimPrefix(path.Clean(binding.ImportPath), "./")
	fileModule := strings.TrimPrefix(sourceModulePath(node.FilePath), "./")
	filePath := strings.TrimPrefix(path.Clean(node.FilePath), "./")
	dir := strings.TrimPrefix(path.Dir(node.FilePath), "./")
	pkg := strings.ReplaceAll(strings.TrimSpace(node.PkgName), ".", "/")
	logicalPath := bindingLogicalPath(binding)
	if imported := strings.TrimSpace(binding.ImportedName); importBindingTargetsSymbol(binding.BindingKind) && imported != "" && imported != "*" && node.Name == imported {
		if logicalPath != "" {
			return bindingLogicalPathMatchesNode(binding, node, logicalPath, pkg, fileModule, dir)
		}
		return importPath == pkg+"/"+imported || strings.HasSuffix(importPath, "/"+pkg+"/"+imported)
	}
	if logicalPath != "" {
		return logicalPath == filePath || bindingLogicalPathMatchesNode(binding, node, logicalPath, pkg, fileModule, dir)
	}
	return importPath == filePath || importPath == fileModule || importPath == dir || strings.HasSuffix(importPath, "/"+filePath) || strings.HasSuffix(importPath, "/"+fileModule) || strings.HasSuffix(importPath, "/"+dir)
}

func bindingLogicalPathMatchesNode(binding graph_store.ImportBinding, node *basetypes.Node, logicalPath, pkg, fileModule, dir string) bool {
	if logicalPath == pkg || logicalPath == fileModule || logicalPath == dir {
		return true
	}
	family := basetypes.CodeUnitLanguageFamily(binding.Language)
	return family == basetypes.CodeUnitLanguageFamily(basetypes.LanguageJavaScript) && path.Base(fileModule) == "index" && path.Dir(fileModule) == logicalPath && node.UnitKind == basetypes.CodeUnitKindModule
}

func bindingLogicalPath(binding graph_store.ImportBinding) string {
	logicalPath := strings.TrimPrefix(path.Clean(binding.UnitHint.LogicalPath), "./")
	if strings.EqualFold(binding.Language, basetypes.LanguageRust) {
		logicalPath = rustBindingLogicalPath(binding.FilePath, logicalPath)
	}
	modulePath := basetypes.ImportCodeUnitHint(binding.Language, binding.UnitHint.ModuleID, "", binding.BindingKind).LogicalPath
	if strings.EqualFold(binding.Language, basetypes.LanguageGo) && modulePath != "" && modulePath != "." {
		if logicalPath == modulePath {
			logicalPath = "."
		} else {
			logicalPath = strings.TrimPrefix(logicalPath, strings.TrimSuffix(modulePath, "/")+"/")
		}
	}
	if strings.HasPrefix(strings.TrimSpace(binding.ImportPath), ".") {
		return strings.TrimPrefix(path.Clean(path.Join(path.Dir(binding.FilePath), binding.UnitHint.LogicalPath)), "./")
	}
	return logicalPath
}

func rustBindingLogicalPath(filePath, logicalPath string) string {
	if logicalPath == "crate" {
		return "src"
	}
	if strings.HasPrefix(logicalPath, "crate/") {
		return path.Join("src", strings.TrimPrefix(logicalPath, "crate/"))
	}
	if !strings.HasPrefix(logicalPath, "self/") && !strings.HasPrefix(logicalPath, "super/") {
		return logicalPath
	}
	base := path.Dir(sourceModulePath(filePath))
	for strings.HasPrefix(logicalPath, "super/") {
		base = path.Dir(base)
		logicalPath = strings.TrimPrefix(logicalPath, "super/")
	}
	logicalPath = strings.TrimPrefix(logicalPath, "self/")
	return path.Join(base, logicalPath)
}

func importBindingTargetsSymbol(kind string) bool {
	return kind == basetypes.ImportBindingKindNamed || kind == basetypes.ImportBindingKindDefault || kind == basetypes.ImportBindingKindStaticMember
}
