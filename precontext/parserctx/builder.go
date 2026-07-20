// Package parserctx 构建解析器使用的只读上下文。
package parserctx

import (
	"os"
	"path/filepath"
	"strings"

	modules2 "github.com/winezer0/codeindex/precontext/modules"
	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/codeindex/precontext/projectdetect"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/parser/basetypes"
)

// Input 表示构造单文件 ParserContext 所需的上下文输入。
type Input struct {
	AbsRoot      string
	RelPath      string
	Language     string
	RepoPrefix   string
	WorkspaceID  string
	ModuleSpecs  []modules2.Spec
	PackageIndex *packageindex.PackageIndex
	TSAliasCache *tsalias.Cache
}

// Build 构造单文件 parser 只读上下文。
func Build(input Input) *basetypes.ParserContext {
	root := effectiveAbsRoot(input.AbsRoot)
	fullPath := filepath.Join(root, input.RelPath)
	projectID := projectdetect.DetectProjectID(fullPath)
	projectRoot := detectProjectRoot(fullPath)
	moduleName := detectModuleName(root, input.RelPath, projectID, input.PackageIndex)
	return &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        root,
			RepoPrefix:  input.RepoPrefix,
			WorkspaceID: input.WorkspaceID,
			ProjectID:   projectID,
		},
		Module: &basetypes.ModuleContext{
			Root:          projectRoot,
			Language:      input.Language,
			ModuleName:    moduleName,
			Dependencies:  dependencies(root, input.ModuleSpecs),
			WorkspacePkgs: workspacePkgs(input.PackageIndex),
			PathAliases:   pathAliases(root, input.RelPath, input.RepoPrefix, input.TSAliasCache),
		},
	}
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

func detectModuleName(root, relPath, fallback string, idx *packageindex.PackageIndex) string {
	relDir := filepath.ToSlash(filepath.Dir(relPath))
	if relDir == "." {
		relDir = ""
	}
	if idx != nil {
		if modulePath := idx.ModulePath(); modulePath != "" {
			if relDir == "" {
				return modulePath
			}
			return modulePath + "/" + relDir
		}
		if pkg, ok := idx.DirToPackage(relDir); ok && pkg != "" {
			return pkg
		}
	}
	if fallback != "" {
		return fallback
	}
	return projectdetect.DetectProjectID(filepath.Join(root, relPath))
}

func dependencies(root string, specs []modules2.Spec) map[string]string {
	if len(specs) == 0 {
		specs = scanManifests(root)
	}
	deps := make(map[string]string, len(specs))
	for _, spec := range specs {
		addDependencyHint(deps, spec)
	}
	return deps
}

func scanManifests(absRoot string) []modules2.Spec {
	var allSpecs []modules2.Spec

	if data, err := os.ReadFile(filepath.Join(absRoot, "go.mod")); err == nil {
		allSpecs = append(allSpecs, modules2.ParseGoMod(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "package.json")); err == nil {
		allSpecs = append(allSpecs, modules2.ParsePackageJSON(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "requirements.txt")); err == nil {
		allSpecs = append(allSpecs, modules2.ParseRequirementsTxt(data)...)
	} else if data, err := os.ReadFile(filepath.Join(absRoot, "pyproject.toml")); err == nil {
		allSpecs = append(allSpecs, modules2.ParsePyProject(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "Cargo.toml")); err == nil {
		allSpecs = append(allSpecs, modules2.ParseCargoToml(data)...)
	}
	if data, err := os.ReadFile(filepath.Join(absRoot, "pom.xml")); err == nil {
		allSpecs = append(allSpecs, modules2.ParsePomXML(data)...)
	}

	return allSpecs
}

func addDependencyHint(deps map[string]string, spec modules2.Spec) {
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

func workspacePkgs(idx *packageindex.PackageIndex) map[string]bool {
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

func detectProjectRoot(filePath string) string {
	dir := filepath.Dir(filePath)
	for {
		if hasProjectMarker(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func hasProjectMarker(dir string) bool {
	for _, marker := range projectdetect.ProjectMarkers {
		info, err := os.Stat(filepath.Join(dir, marker))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}
