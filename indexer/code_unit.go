package indexer

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// applyCodeUnitIdentity assigns one deterministic language-level unit to a node.
func applyCodeUnitIdentity(node *basetypes.Node) {
	if node == nil || node.ScopeID == "" || node.Language == "" {
		return
	}
	kind, logicalPath := codeUnitCoordinates(node)
	if logicalPath == "" {
		return
	}
	node.UnitKind = kind
	moduleID := codeUnitModuleID(node)
	node.UnitID = strings.Join([]string{node.ScopeID, node.ProjectID, basetypes.CodeUnitLanguageFamily(node.Language), kind, moduleID, logicalPath}, "\x00")
	applyContainerAccessBoundary(node, logicalPath)
	basetypes.FillDeclarationAccessIdentity(node)
}

// applyContainerAccessBoundary stamps language-level container restrictions.
func applyContainerAccessBoundary(node *basetypes.Node, logicalPath string) {
	if node == nil {
		return
	}
	if node.Language == basetypes.LanguageRust {
		applyRustModuleAccessBoundary(node, logicalPath)
		return
	}
	if node.Language != basetypes.LanguageGo {
		return
	}
	root, restricted := goInternalAccessRoot(logicalPath)
	if !restricted {
		return
	}
	if node.Meta == nil {
		node.Meta = make(map[string]any)
	}
	node.Meta[basetypes.MetaAccessScope] = basetypes.AccessScopeDirectorySubtree
	node.Meta[basetypes.MetaAccessRoot] = root
	node.Meta[basetypes.MetaAccessID] = strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.ProjectID}, "::")
}

// applyRustModuleAccessBoundary resolves parser module markers to project-relative paths.
func applyRustModuleAccessBoundary(node *basetypes.Node, logicalPath string) {
	if node.Meta == nil || node.Meta[basetypes.MetaAccessScope] != basetypes.AccessScopeDirectorySubtree {
		return
	}
	root, _ := node.Meta[basetypes.MetaAccessRoot].(string)
	current := logicalPath
	if path.Base(cleanNodeFilePath(node)) == "mod.rs" {
		current = path.Dir(cleanNodeFilePath(node))
	}
	switch {
	case root == basetypes.AccessRootCurrentModule:
		root = current
	case root == basetypes.AccessRootParentModule:
		root = path.Dir(current)
	case strings.HasPrefix(root, basetypes.AccessRootCratePrefix):
		crateRelative := strings.TrimPrefix(root, basetypes.AccessRootCratePrefix)
		first, _, _ := strings.Cut(strings.Trim(logicalPath, "/"), "/")
		root = path.Join(first, crateRelative)
	case strings.HasPrefix(root, basetypes.AccessRootCurrentPrefix):
		root = path.Join(current, strings.TrimPrefix(root, basetypes.AccessRootCurrentPrefix))
	case strings.HasPrefix(root, basetypes.AccessRootParentPrefix):
		root = path.Join(path.Dir(current), strings.TrimPrefix(root, basetypes.AccessRootParentPrefix))
	}
	node.Meta[basetypes.MetaAccessRoot] = root
	node.Meta[basetypes.MetaAccessID] = strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.ProjectID}, "::")
}

// goInternalAccessRoot returns the parent of the nearest enclosing internal segment.
func goInternalAccessRoot(logicalPath string) (string, bool) {
	parts := strings.Split(strings.Trim(path.Clean(logicalPath), "/"), "/")
	internalIndex := -1
	for index, part := range parts {
		if part == "internal" {
			internalIndex = index
		}
	}
	if internalIndex < 0 {
		return "", false
	}
	if internalIndex == 0 {
		return ".", true
	}
	return path.Join(parts[:internalIndex]...), true
}

func codeUnitModuleID(node *basetypes.Node) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	moduleID, _ := node.Meta[basetypes.MetaModuleName].(string)
	return strings.TrimSpace(moduleID)
}

func codeUnitCoordinates(node *basetypes.Node) (string, string) {
	return codeUnitResolverFor(node.Language).resolve(node)
}

type codeUnitResolver interface {
	resolve(*basetypes.Node) (string, string)
}

type codeUnitResolverFunc func(*basetypes.Node) (string, string)

// resolve invokes the selected code-unit policy.
func (resolver codeUnitResolverFunc) resolve(node *basetypes.Node) (string, string) {
	return resolver(node)
}

// codeUnitResolverFor selects the language-family code-unit policy.
func codeUnitResolverFor(language string) codeUnitResolver {
	switch strings.ToLower(language) {
	case basetypes.LanguageGo:
		return codeUnitResolverFunc(resolveGoCodeUnit)
	case basetypes.LanguageJava, basetypes.LanguageKotlin, basetypes.LanguageCSharp, basetypes.LanguagePHP:
		return codeUnitResolverFunc(resolveNamespaceCodeUnit)
	case basetypes.LanguageRust:
		return codeUnitResolverFunc(resolveRustCodeUnit)
	case basetypes.LanguageC, basetypes.LanguageCpp:
		return codeUnitResolverFunc(resolveCCodeUnit)
	case basetypes.LanguagePython, basetypes.LanguageJavaScript, basetypes.LanguageTypeScript:
		return codeUnitResolverFunc(resolveScriptCodeUnit)
	default:
		return codeUnitResolverFunc(resolveDefaultCodeUnit)
	}
}

// resolveGoCodeUnit maps a Go file to its directory-backed package.
func resolveGoCodeUnit(node *basetypes.Node) (string, string) {
	return basetypes.CodeUnitKindPackage, path.Dir(cleanNodeFilePath(node))
}

// resolveNamespaceCodeUnit maps namespace-oriented languages by declared package first.
func resolveNamespaceCodeUnit(node *basetypes.Node) (string, string) {
	filePath := cleanNodeFilePath(node)
	pkgName := strings.TrimSpace(node.PkgName)
	if pkgName != "" {
		return basetypes.CodeUnitKindNamespace, strings.ReplaceAll(pkgName, ".", "/")
	}
	return basetypes.CodeUnitKindNamespace, path.Dir(filePath)
}

// resolveRustCodeUnit maps crate roots and nested Rust modules.
func resolveRustCodeUnit(node *basetypes.Node) (string, string) {
	filePath := cleanNodeFilePath(node)
	base := path.Base(filePath)
	if base == "lib.rs" || base == "main.rs" {
		return basetypes.CodeUnitKindCrate, path.Dir(filePath)
	}
	if base == "mod.rs" {
		return basetypes.CodeUnitKindModule, path.Dir(filePath)
	}
	return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
}

// resolveCCodeUnit distinguishes headers from translation units.
func resolveCCodeUnit(node *basetypes.Node) (string, string) {
	filePath := cleanNodeFilePath(node)
	switch strings.ToLower(path.Ext(filePath)) {
	case ".h", ".hh", ".hpp", ".hxx":
		return basetypes.CodeUnitKindHeader, sourceModulePath(filePath)
	default:
		return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
	}
}

// resolveScriptCodeUnit maps script modules and Python package initializers.
func resolveScriptCodeUnit(node *basetypes.Node) (string, string) {
	filePath := cleanNodeFilePath(node)
	if strings.EqualFold(node.Language, basetypes.LanguagePython) && path.Base(filePath) == "__init__.py" {
		return basetypes.CodeUnitKindPackage, path.Dir(filePath)
	}
	return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
}

// resolveDefaultCodeUnit provides the package-or-module policy for other languages.
func resolveDefaultCodeUnit(node *basetypes.Node) (string, string) {
	filePath := path.Clean(strings.TrimSpace(node.FilePath))
	pkgName := strings.TrimSpace(node.PkgName)
	if pkgName != "" {
		return basetypes.CodeUnitKindPackage, pkgName
	}
	return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
}

// cleanNodeFilePath returns one canonical slash-oriented node path.
func cleanNodeFilePath(node *basetypes.Node) string {
	return path.Clean(strings.TrimSpace(node.FilePath))
}

func sourceModulePath(filePath string) string {
	ext := path.Ext(filePath)
	return strings.TrimSuffix(filePath, ext)
}
