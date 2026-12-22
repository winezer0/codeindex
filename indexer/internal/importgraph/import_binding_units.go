package importgraph

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/enrich/tsaliaslink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// TargetUnitOptions configures import target unit resolution.
type TargetUnitOptions struct {
	Graph              graph_store.ContextGraphWriter
	Scopes             []scope.CodeScope
	TSAliasCache       *tsalias.Cache
	RepoPrefix         string
	RootPath           string
	BuildParserContext func(string, string) (*basetypes.ParserContext, error)
}

// PersistImportBindingTargetUnits resolves unique project-local code units after graph construction.
func PersistImportBindingTargetUnits(ctx context.Context, options TargetUnitOptions) error {
	reader, readable := options.Graph.(graph_store.ScopedImportBindingSnapshotReader)
	writer, writable := options.Graph.(graph_store.ScopedImportBindingWriter)
	if !readable || !writable {
		return nil
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, options.Graph)
	if err != nil {
		return err
	}
	unitIndex := newBindingUnitIndex(nodes)
	for _, codeScope := range options.Scopes {
		bindings, readErr := reader.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if readErr != nil {
			return readErr
		}
		unitIndex.addExportedUnits(nodes, bindings)
		changed := make([]graph_store.ImportBinding, 0)
		for _, binding := range bindings {
			originalHint := binding.UnitHint
			originalModuleClass := binding.ModuleClass
			if binding.ModuleClass == basetypes.ModuleUnknown {
				if options.BuildParserContext == nil {
					return fmt.Errorf("parser context builder is unavailable")
				}
				parserContext, contextErr := options.BuildParserContext(binding.FilePath, binding.Language)
				if contextErr != nil {
					return contextErr
				}
				binding.ModuleClass = langimports.ClassifyImportModule(parserContext, binding.Language, binding.ImportPath)
			}
			if logicalPath := tsaliaslink.ResolveBindingLogicalPath(options.TSAliasCache, binding.FilePath, binding.ImportPath, options.RepoPrefix, options.RootPath); logicalPath != "" {
				binding.UnitHint.LogicalPath = logicalPath
			}
			target, candidates, state := unitIndex.resolve(binding)
			if target == "" && len(candidates) == 0 && basetypes.IsExternalModuleClass(binding.ModuleClass) {
				target = ""
				candidates = []string{}
				state = basetypes.ResolutionExternal
			}
			if binding.UnitHint == originalHint && binding.ModuleClass == originalModuleClass && target == binding.TargetUnitID && state == binding.ResolutionState && equalStrings(candidates, binding.CandidateUnitIDs) {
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

// UniqueBindingTargetUnit returns a uniquely resolved target unit, if available.
func UniqueBindingTargetUnit(binding graph_store.ImportBinding, nodes []*basetypes.Node) string {
	return uniqueBindingTargetUnit(binding, nodes)
}

func bindingTargetUnit(binding graph_store.ImportBinding, nodes []*basetypes.Node) (string, []string, basetypes.ResolutionState) {
	return newBindingUnitIndex(nodes).resolve(binding)
}

// BindingTargetUnit resolves a binding to a target, candidates, and resolution state.
func BindingTargetUnit(binding graph_store.ImportBinding, nodes []*basetypes.Node) (string, []string, basetypes.ResolutionState) {
	return bindingTargetUnit(binding, nodes)
}

type bindingUnitIndex struct {
	local     map[string]map[string]struct{}
	scope     map[string]map[string]struct{}
	workspace map[string]map[string]struct{}
	files     map[string]map[string]struct{}
}

func newBindingUnitIndex(nodes []*basetypes.Node) bindingUnitIndex {
	index := bindingUnitIndex{
		local: make(map[string]map[string]struct{}), scope: make(map[string]map[string]struct{}),
		workspace: make(map[string]map[string]struct{}), files: make(map[string]map[string]struct{}),
	}
	for _, node := range nodes {
		if node == nil || node.UnitID == "" {
			continue
		}
		if node.Kind == basetypes.KindFile {
			index.addFile(node)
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

func (index bindingUnitIndex) addFile(node *basetypes.Node) {
	key := bindingFileKey(node.ScopeID, node.ProjectID, node.Language, node.FilePath)
	if index.files[key] == nil {
		index.files[key] = make(map[string]struct{})
	}
	index.files[key][node.UnitID] = struct{}{}
}

func (index bindingUnitIndex) add(node *basetypes.Node, coordinate, symbol string) {
	moduleID := identity.CodeUnitModuleID(node)
	key := bindingUnitKey(node.ScopeID, node.ProjectID, node.Language, node.UnitKind, moduleID, coordinate, symbol)
	if index.local[key] == nil {
		index.local[key] = make(map[string]struct{})
	}
	index.local[key][node.UnitID] = struct{}{}
	scopeKey := bindingScopeUnitKey(node.ScopeID, node.ProjectID, node.Language, node.UnitKind, coordinate, symbol)
	if index.scope[scopeKey] == nil {
		index.scope[scopeKey] = make(map[string]struct{})
	}
	index.scope[scopeKey][node.UnitID] = struct{}{}
	workspaceKey := bindingWorkspaceUnitKey(node.WorkspaceID, node.Language, node.UnitKind, path.Join(moduleID, coordinate), symbol)
	if index.workspace[workspaceKey] == nil {
		index.workspace[workspaceKey] = make(map[string]struct{})
	}
	index.workspace[workspaceKey][node.UnitID] = struct{}{}
	if langimports.CodeUnitLanguageFamily(node.Language) == langimports.CodeUnitLanguageFamily(basetypes.LanguageRust) && node.Meta != nil {
		packageID, _ := node.Meta[basetypes.MetaModuleName].(string)
		packageID = strings.TrimSpace(packageID)
		if packageID != "" && packageID != moduleID {
			workspaceKey = bindingWorkspaceUnitKey(node.WorkspaceID, node.Language, node.UnitKind, path.Join(packageID, coordinate), symbol)
			if index.workspace[workspaceKey] == nil {
				index.workspace[workspaceKey] = make(map[string]struct{})
			}
			index.workspace[workspaceKey][node.UnitID] = struct{}{}
		}
	}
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
	var units map[string]struct{}
	if strings.EqualFold(binding.Language, basetypes.LanguagePHP) && binding.BindingKind == basetypes.ImportBindingKindInclude {
		units = index.files[bindingFileKey(binding.ScopeID, binding.ProjectID, binding.Language, logicalPath)]
	}
	key := bindingUnitKey(binding.ScopeID, binding.ProjectID, binding.Language, binding.UnitHint.UnitKind, binding.UnitHint.ModuleID, logicalPath, symbol)
	if len(units) == 0 {
		units = index.local[key]
	}
	if len(units) == 0 && strings.TrimSpace(binding.UnitHint.ModuleID) != "" {
		key = bindingUnitKey(binding.ScopeID, binding.ProjectID, binding.Language, binding.UnitHint.UnitKind, "", logicalPath, symbol)
		units = index.local[key]
	}
	if len(units) == 0 && (strings.TrimSpace(binding.UnitHint.ModuleID) == "" ||
		(strings.EqualFold(binding.Language, basetypes.LanguageRust) && binding.BindingKind == basetypes.ImportBindingKindNamespace)) {
		// Parser hints can omit a module ID. Rust `mod name;` hints can also use
		// the local module name while indexed units carry the crate identity.
		// Resolve those bindings against the scope-local path index; it retains
		// ambiguity when multiple crate identities share the same module path.
		paths := append([]string{logicalPath}, bindingLogicalPathAlternatives(binding, logicalPath)...)
		for _, candidatePath := range paths {
			key = bindingScopeUnitKey(binding.ScopeID, binding.ProjectID, binding.Language, binding.UnitHint.UnitKind, candidatePath, symbol)
			units = index.scope[key]
			if len(units) > 0 {
				break
			}
		}
	}
	if len(units) == 0 && bindingCanTargetWorkspaceUnit(binding) {
		key = bindingWorkspaceUnitKey(binding.WorkspaceID, binding.Language, binding.UnitHint.UnitKind, binding.ImportPath, symbol)
		units = index.workspace[key]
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

func bindingFileKey(scopeID, projectID, language, filePath string) string {
	return strings.Join([]string{
		scopeID, projectID, langimports.CodeUnitLanguageFamily(language), strings.TrimPrefix(path.Clean(filePath), "./"),
	}, "\x00")
}

func bindingCanTargetWorkspaceUnit(binding graph_store.ImportBinding) bool {
	importPath := strings.TrimSpace(binding.ImportPath)
	return importPath != "" && !strings.HasPrefix(importPath, ".") && !strings.HasPrefix(importPath, "/")
}

func bindingLogicalPathAlternatives(binding graph_store.ImportBinding, logicalPath string) []string {
	if !strings.EqualFold(binding.Language, basetypes.LanguageRust) || logicalPath == "" {
		return nil
	}
	// Standalone crates can place lib.rs and its modules directly at the root.
	if strings.HasPrefix(binding.UnitHint.LogicalPath, "crate/") && strings.HasPrefix(logicalPath, "src/") {
		return []string{strings.TrimPrefix(logicalPath, "src/")}
	}
	if strings.Contains(logicalPath, "/") {
		return nil
	}
	return []string{path.Join(path.Dir(binding.FilePath), logicalPath), path.Join("src", logicalPath)}
}

func bindingWorkspaceUnitKey(workspaceID, language, unitKind, coordinate, symbol string) string {
	return strings.Join([]string{workspaceID, langimports.CodeUnitLanguageFamily(language), unitKind, strings.TrimPrefix(path.Clean(coordinate), "./"), symbol}, "\x00")
}

func bindingScopeUnitKey(scopeID, projectID, language, unitKind, coordinate, symbol string) string {
	return bindingUnitKey(scopeID, projectID, language, unitKind, "", coordinate, symbol)
}

func bindingUnitKey(scopeID, projectID, language, unitKind, moduleID, coordinate, symbol string) string {
	return strings.Join([]string{scopeID, projectID, langimports.CodeUnitLanguageFamily(language), unitKind, strings.TrimSpace(moduleID), path.Clean(coordinate), symbol}, "\x00")
}

func nodeUnitCoordinates(node *basetypes.Node) []string {
	filePath := strings.TrimPrefix(path.Clean(node.FilePath), "./")
	fileModule := strings.TrimPrefix(identity.SourceModulePath(node.FilePath), "./")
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

// BindingLogicalPath returns the normalized project-relative import path.
func BindingLogicalPath(binding graph_store.ImportBinding) string {
	return bindingLogicalPath(binding)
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
	base := path.Dir(identity.SourceModulePath(filePath))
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
