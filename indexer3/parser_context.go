package indexer3

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/context/projectdetect"
	"github.com/winezer0/codeindex/modules"
	"github.com/winezer0/codeindex/resolver3/tsalias"
	"github.com/winezer0/parser/basetypes"
)

// buildParserContext 构造单文件 parser 只读上下文。
func (idx *Indexer3) buildParserContext(absRoot, relPath, lang string) *basetypes.ParserContext {
	root := idx.effectiveAbsRoot(absRoot)
	fullPath := filepath.Join(root, relPath)
	projectID := projectdetect.DetectProjectID(fullPath)
	projectRoot := detectProjectRoot(fullPath)
	moduleName := idx.detectModuleName(root, relPath, projectID)
	return &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        root,
			RepoPrefix:  idx.repoPrefix,
			WorkspaceID: idx.workspaceID,
			ProjectID:   projectID,
		},
		Module: &basetypes.ModuleContext{
			Root:          projectRoot,
			Language:      lang,
			ModuleName:    moduleName,
			Dependencies:  idx.parserContextDependencies(root),
			WorkspacePkgs: idx.parserContextWorkspacePkgs(root),
			PathAliases:   idx.parserContextPathAliases(root, relPath),
		},
	}
}

func (idx *Indexer3) detectModuleName(root, relPath, fallback string) string {
	idx.ensurePackageIndex(root)
	relDir := filepath.ToSlash(filepath.Dir(relPath))
	if relDir == "." {
		relDir = ""
	}
	if idx.packageIndex != nil {
		if modulePath := idx.packageIndex.ModulePath(); modulePath != "" {
			if relDir == "" {
				return modulePath
			}
			return modulePath + "/" + relDir
		}
		if pkg, ok := idx.packageIndex.DirToPackage(relDir); ok && pkg != "" {
			return pkg
		}
	}
	if fallback != "" {
		return fallback
	}
	return projectdetect.DetectProjectID(filepath.Join(root, relPath))
}

func (idx *Indexer3) parserContextDependencies(root string) map[string]string {
	specs := idx.moduleSpecs
	if len(specs) == 0 {
		specs = scanManifests(root)
	}
	deps := make(map[string]string, len(specs))
	for _, spec := range specs {
		addDependencyHint(deps, spec)
	}
	return deps
}

func addDependencyHint(deps map[string]string, spec modules.Spec) {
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

func (idx *Indexer3) parserContextWorkspacePkgs(root string) map[string]bool {
	idx.ensurePackageIndex(root)
	pkgs := map[string]bool{}
	modulePath := idx.packageIndex.ModulePath()
	if modulePath != "" {
		pkgs[modulePath] = true
	}
	for _, pkg := range idx.packageIndex.Packages() {
		if pkg != "" {
			pkgs[pkg] = true
		}
		for _, dir := range idx.packageIndex.PackageToDirs(pkg) {
			addWorkspaceDirHints(pkgs, modulePath, dir)
		}
	}
	return pkgs
}

func (idx *Indexer3) ensurePackageIndex(root string) {
	if idx.packageIndex != nil {
		return
	}
	idx.packageIndex = modules.NewPackageIndex()
	_ = idx.packageIndex.ScanRepo(root)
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

func (idx *Indexer3) parserContextPathAliases(root, relPath string) map[string]string {
	if idx.tsalias == nil {
		return nil
	}
	collection := idx.tsalias.LoadCollection(idx.repoPrefix, root)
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

func (idx *Indexer3) effectiveAbsRoot(absRoot string) string {
	if absRoot == "" {
		absRoot = idx.rootPath
	}
	if absRoot == "" {
		absRoot = "."
	}
	if root, err := filepath.Abs(absRoot); err == nil {
		return root
	}
	return absRoot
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
