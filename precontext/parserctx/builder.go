// Package parserctx builds the read-only context used by the parser.
package parserctx

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/moduleindex"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/codeindex/precontext/projectindex"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// Input represents the context needed to build a per-file ParserContext.
type Input struct {
	AbsRoot            string
	RelPath            string
	Language           string
	RepoPrefix         string
	WorkspaceID        string
	ScopeID            string
	ModuleSpecs        []manifest.Spec
	PackageIndex       *pkgindex.PackageIndex
	ProjectIndex       *projectindex.Index
	ModuleIndex        *moduleindex.Index
	TSAliasCache       *tsalias.Cache
	ImportNames        basetypes.ImportNames
	RuntimeEnvironment basetypes.RuntimeEnvironment
	SystemEnvironment  basetypes.SystemEnvironment
}

// Build constructs the read-only context for a single-file parser.
func Build(input Input) (*basetypes.ParserContext, error) {
	root := effectiveAbsRoot(input.AbsRoot)
	project := lookupProject(input.ProjectIndex, input.RelPath)
	projectID := project.ID
	if projectID == "" {
		projectID = "."
	}
	projectRoot := project.Root
	if projectRoot == "" {
		projectRoot = root
	}
	moduleName := detectModuleName(input.PackageIndex)
	moduleLanguage := input.Language
	moduleDeps := input.ModuleSpecs
	runtimeEnvironment := input.RuntimeEnvironment
	rustCrateName, rustTargetID := "", ""
	rustTargetState := basetypes.RustCrateTargetState("")
	rustLibraryName, rustLibraryTargetID := "", ""
	if input.ModuleIndex != nil {
		moduleName = ""
		moduleDeps = nil
		if module, ok := input.ModuleIndex.LookupRelPath(input.RelPath, input.Language); ok {
			if module.ProjectID != "" {
				projectID = module.ProjectID
			}
			projectRoot = module.Root
			if module.Name != "" {
				moduleName = module.Name
			}
			if strings.EqualFold(input.Language, basetypes.LanguageRust) && module.Ecosystem == moduleindex.EcosystemCargo {
				target, state := module.RustTargetForPath(input.RelPath)
				rustTargetState = state
				if state == basetypes.RustCrateTargetResolved {
					rustCrateName = target.CrateName
					rustTargetID = target.Identity
				}
				rustLibraryName = module.RustLibraryCrateName
				rustLibraryTargetID = module.RustLibraryTargetID
			}
			moduleDeps = append(moduleDeps, module.Dependencies...)
			if runtimeEnvironment == "" {
				runtimeEnvironment = module.Runtime
			}
		}
	}
	scopeID, err := scope.BuildScopeID(input.WorkspaceID, input.RepoPrefix, projectID)
	if err != nil {
		return nil, fmt.Errorf("build parser scope: %w", err)
	}
	if input.ScopeID != "" && input.ScopeID != scopeID {
		return nil, fmt.Errorf("parser scope ID %q does not match identity tuple, want %q", input.ScopeID, scopeID)
	}
	return &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        root,
			RepoPrefix:  input.RepoPrefix,
			WorkspaceID: input.WorkspaceID,
			ProjectID:   projectID,
			ScopeID:     scopeID,
		},
		Module: &basetypes.ModuleContext{
			ModuleClass:          basetypes.ModuleLocalProject,
			Root:                 projectRoot,
			Language:             moduleLanguage,
			ModuleName:           moduleName,
			RustCrateName:        rustCrateName,
			RustCrateTargetID:    rustTargetID,
			RustCrateTargetState: rustTargetState,
			RustLibraryCrateName: rustLibraryName,
			RustLibraryTargetID:  rustLibraryTargetID,
			RuntimeEnvironment:   runtimeEnvironment,
			SystemEnvironment:    input.SystemEnvironment,
			Dependencies:         dependencies(moduleDeps),
			WorkspacePkgs:        workspacePkgs(input.PackageIndex),
			PathAliases:          pathAliases(root, input.RelPath, input.RepoPrefix, input.TSAliasCache),
			ImportNames:          input.ImportNames,
		},
	}, nil
}
func lookupProject(idx *projectindex.Index, relPath string) projectindex.Project {
	if idx == nil {
		return projectindex.Project{ID: ".", RelRoot: "."}
	}
	project, ok := idx.LookupRelPath(relPath)
	if !ok {
		return projectindex.Project{ID: ".", RelRoot: "."}
	}
	return project
}
func effectiveAbsRoot(absRoot string) string {
	if absRoot == "" {
		absRoot = "."
	}
	if root, err := filepath.Abs(absRoot); err == nil {
		return root
	}
	return absRoot
}
func detectModuleName(idx *pkgindex.PackageIndex) string {
	if idx != nil {
		return idx.ModulePath()
	}
	return ""
}
func dependencies(specs []manifest.Spec) map[string]string {
	deps := make(map[string]string, len(specs))
	for _, spec := range specs {
		addDependencyHint(deps, spec)
	}
	return deps
}
func addDependencyHint(deps map[string]string, spec manifest.Spec) {
	if spec.Path == "" {
		return
	}
	deps[spec.Path] = spec.Version
	if spec.Alias != "" {
		deps[spec.Alias] = spec.Version
	}
	if spec.Replace != "" && !isLocalModuleReplacement(spec.Replace) {
		deps[spec.Replace] = spec.Version
	}
}
func isLocalModuleReplacement(path string) bool {
	return strings.HasPrefix(path, ".") || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "\\")
}
func workspacePkgs(idx *pkgindex.PackageIndex) map[string]bool {
	pkgs := map[string]bool{}
	if idx == nil {
		return pkgs
	}
	modulePath := idx.ModulePath()
	if modulePath != "" {
		pkgs[modulePath] = true
	}
	for _, pkg := range idx.Packages() {
		if pkg != "" {
			pkgs[pkg] = true
		}
		for _, dir := range idx.PackageToDirs(pkg) {
			addWorkspaceDirHints(pkgs, modulePath, dir)
		}
	}
	return pkgs
}
func addWorkspaceDirHints(pkgs map[string]bool, modulePath, dir string) {
	dir = filepath.ToSlash(dir)
	if dir == "." || dir == "" {
		return
	}
	pkgs[dir] = true
	if modulePath != "" {
		pkgs[modulePath+"/"+dir] = true
	}
}
func pathAliases(root, relPath, repoPrefix string, cache *tsalias.Cache) map[string]string {
	if cache == nil {
		return nil
	}
	collection := cache.LoadCollection(repoPrefix, root)
	if collection == nil {
		return nil
	}
	aliasMap := collection.FindForFile(relPath)
	return pathAliasesFromTS(aliasMap)
}
func pathAliasesFromTS(aliasMap *tsalias.Map) map[string]string {
	if aliasMap == nil {
		return nil
	}
	out := map[string]string{}
	for _, entry := range aliasMap.Entries {
		alias := normalizeAliasKey(entry.AliasPrefix)
		target := normalizeAliasTarget(aliasMap, firstAliasTarget(entry))
		if alias != "" && target != "" {
			out[alias] = target
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
func firstAliasTarget(entry tsalias.Alias) string {
	if len(entry.Targets) > 0 {
		return entry.Targets[0].Prefix
	}
	return entry.TargetPrefix
}
func normalizeAliasKey(alias string) string {
	alias = strings.TrimSuffix(alias, "*")
	return strings.TrimRight(alias, "/.\\:")
}
func normalizeAliasTarget(aliasMap *tsalias.Map, target string) string {
	target = strings.TrimSuffix(target, "*")
	if aliasMap.BaseURL != "" {
		target = filepath.ToSlash(filepath.Join(aliasMap.BaseURL, target))
	}
	if aliasMap.DirPrefix != "" {
		target = filepath.ToSlash(filepath.Join(aliasMap.DirPrefix, target))
	}
	return strings.TrimRight(target, "/.\\:")
}
