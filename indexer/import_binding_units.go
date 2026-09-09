package indexer

import (
	"context"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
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
	unitIndex := newBindingUnitIndex(nodes)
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
			target, candidates, state := unitIndex.resolve(binding)
			if target == "" && binding.TargetUnitID == "" && binding.ModuleClass != basetypes.ModuleLocalProject {
				continue
			}
			if target == binding.TargetUnitID && state == binding.ResolutionState && equalStrings(candidates, binding.CandidateUnitIDs) {
				continue
			}
			binding.TargetUnitID = target
			binding.CandidateUnitIDs = candidates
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
	target, _, state := bindingTargetUnit(binding, nodes)
	if state != basetypes.ResolutionResolved {
		return ""
	}
	return target
}

func bindingTargetUnit(binding graph_store.ImportBinding, nodes []*basetypes.Node) (string, []string, basetypes.ResolutionState) {
	return newBindingUnitIndex(nodes).resolve(binding)
}

type bindingUnitIndex map[string]map[string]struct{}

func newBindingUnitIndex(nodes []*basetypes.Node) bindingUnitIndex {
	index := make(bindingUnitIndex)
	for _, node := range nodes {
		if node == nil || node.UnitID == "" {
			continue
		}
		for _, coordinate := range nodeUnitCoordinates(node) {
			index.add(node, coordinate, "")
			if node.Name != "" {
				index.add(node, coordinate, node.Name)
			}
		}
	}
	return index
}

func (index bindingUnitIndex) add(node *basetypes.Node, coordinate, symbol string) {
	moduleID := codeUnitModuleID(node)
	key := bindingUnitKey(node.ScopeID, node.ProjectID, node.Language, node.UnitKind, moduleID, coordinate, symbol)
	if index[key] == nil {
		index[key] = make(map[string]struct{})
	}
	index[key][node.UnitID] = struct{}{}
}

func (index bindingUnitIndex) resolve(binding graph_store.ImportBinding) (string, []string, basetypes.ResolutionState) {
	logicalPath := bindingLogicalPath(binding)
	if logicalPath == "" {
		logicalPath = strings.TrimPrefix(path.Clean(binding.ImportPath), "./")
	}
	symbol := ""
	if importBindingTargetsSymbol(binding.BindingKind) && binding.ImportedName != "" && binding.ImportedName != "*" {
		symbol = binding.ImportedName
	}
	key := bindingUnitKey(binding.ScopeID, binding.ProjectID, binding.Language, binding.UnitHint.UnitKind, binding.UnitHint.ModuleID, logicalPath, symbol)
	units := index[key]
	if len(units) == 0 && strings.TrimSpace(binding.UnitHint.ModuleID) != "" {
		key = bindingUnitKey(binding.ScopeID, binding.ProjectID, binding.Language, binding.UnitHint.UnitKind, "", logicalPath, symbol)
		units = index[key]
	}
	candidates := make([]string, 0, len(units))
	for unitID := range units {
		candidates = append(candidates, unitID)
	}
	sort.Strings(candidates)
	if len(candidates) == 1 {
		return candidates[0], candidates, basetypes.ResolutionResolved
	}
	if len(candidates) > 1 {
		return "", candidates, basetypes.ResolutionAmbiguous
	}
	return "", nil, basetypes.ResolutionUnresolved
}

func bindingUnitKey(scopeID, projectID, language, unitKind, moduleID, coordinate, symbol string) string {
	return strings.Join([]string{scopeID, projectID, langimports.CodeUnitLanguageFamily(language), unitKind, strings.TrimSpace(moduleID), path.Clean(coordinate), symbol}, "\x00")
}

func nodeUnitCoordinates(node *basetypes.Node) []string {
	filePath := strings.TrimPrefix(path.Clean(node.FilePath), "./")
	fileModule := strings.TrimPrefix(sourceModulePath(node.FilePath), "./")
	dir := strings.TrimPrefix(path.Dir(node.FilePath), "./")
	pkg := strings.ReplaceAll(strings.TrimSpace(node.PkgName), ".", "/")
	seen := make(map[string]struct{})
	coordinates := make([]string, 0, 5)
	for _, coordinate := range []string{filePath, fileModule, dir, pkg} {
		if coordinate == "" || coordinate == "." {
			continue
		}
		if _, exists := seen[coordinate]; !exists {
			seen[coordinate] = struct{}{}
			coordinates = append(coordinates, coordinate)
		}
	}
	if langimports.CodeUnitLanguageFamily(node.Language) == langimports.CodeUnitLanguageFamily(basetypes.LanguageJavaScript) && path.Base(fileModule) == "index" {
		coordinates = append(coordinates, path.Dir(fileModule))
	}
	return coordinates
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func bindingLogicalPath(binding graph_store.ImportBinding) string {
	logicalPath := strings.TrimPrefix(path.Clean(binding.UnitHint.LogicalPath), "./")
	if strings.EqualFold(binding.Language, basetypes.LanguageRust) {
		logicalPath = rustBindingLogicalPath(binding.FilePath, logicalPath)
	}
	modulePath := langimports.ImportCodeUnitHint(binding.Language, binding.UnitHint.ModuleID, "", binding.BindingKind).LogicalPath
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
