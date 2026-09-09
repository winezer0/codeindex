package indexer

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/indexer/language"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// applyCodeUnitIdentity assigns one deterministic language-level unit to a node.
func applyCodeUnitIdentity(node *basetypes.Node) {
	if node == nil {
		return
	}
	if node.ScopeID == "" || node.Language == "" {
		materializeScopedBoundaryState(node)
		return
	}
	kind, logicalPath := codeUnitCoordinates(node)
	if logicalPath == "" {
		materializeScopedBoundaryState(node)
		return
	}
	node.UnitKind = kind
	moduleID := codeUnitModuleID(node)
	node.UnitID = strings.Join([]string{node.ScopeID, node.ProjectID, langimports.CodeUnitLanguageFamily(node.Language), kind, moduleID, logicalPath}, "\x00")
	if err := resolveAccessBoundaries(node, logicalPath); err != nil {
		node.AccessBoundaryState = basetypes.AccessBoundaryStateIncomplete
		return
	}
	node.AccessBoundaryState = basetypes.AccessBoundaryStateComplete
	if err := callable.ValidateIndexedAccessBoundaries(node); err != nil {
		node.AccessBoundaryState = basetypes.AccessBoundaryStateIncomplete
	}
}

func materializeScopedBoundaryState(node *basetypes.Node) {
	if node == nil || node.ScopeID == "" || node.AccessBoundaryState != basetypes.AccessBoundaryStateParsed {
		return
	}
	node.AccessBoundaryState = basetypes.AccessBoundaryStateComplete
	for _, boundary := range callable.AccessBoundaries(node) {
		if boundary.Scope != basetypes.AccessScopeUnrestricted && (boundary.Identity == "" || (boundary.Scope == basetypes.AccessScopeDirectorySubtree && boundary.Root == "")) {
			node.AccessBoundaryState = basetypes.AccessBoundaryStateIncomplete
			return
		}
	}
}

// resolveAccessBoundaries resolves parser facts and appends language-container constraints.
func resolveAccessBoundaries(node *basetypes.Node, logicalPath string) error {
	boundaries := callable.AccessBoundaries(node)
	for index := range boundaries {
		resolveAccessBoundary(node, logicalPath, &boundaries[index])
	}
	if node.Language == basetypes.LanguageGo {
		if root, restricted := goInternalAccessRoot(logicalPath); restricted {
			boundaries = append(boundaries, basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: root,
				Identity: projectAccessIdentity(node), Origin: basetypes.AccessBoundaryOriginContainer})
		}
	}
	callable.SetAccessBoundaries(node, boundaries)
	return callable.NormalizeAccessBoundaries(node)
}

func resolveAccessBoundary(node *basetypes.Node, logicalPath string, boundary *basetypes.AccessBoundaryFact) {
	switch boundary.Scope {
	case basetypes.AccessScopeFile:
		boundary.Identity = cleanNodeFilePath(node)
	case basetypes.AccessScopePackage, basetypes.AccessScopeModule:
		boundary.Identity = node.UnitID
	case basetypes.AccessScopeProject:
		boundary.Identity = projectAccessIdentity(node)
	case basetypes.AccessScopeCrate:
		boundary.Identity = language.ResolveRustCrateIdentity(node)
	case basetypes.AccessScopeCompilationModule:
		boundary.Identity = buildIdentityMeta(node, basetypes.MetaCompilationID)
	case basetypes.AccessScopeAssembly:
		boundary.Identity = buildIdentityMeta(node, basetypes.MetaAssemblyID)
	case basetypes.AccessScopeDirectorySubtree:
		boundary.Identity = projectAccessIdentity(node)
		if node.Language == basetypes.LanguageRust {
			boundary.Root = language.ResolveRustAccessRoot(node, logicalPath, boundary.Root)
		}
	}
}

// buildIdentityMeta reads one explicit build-unit identity from node metadata.
func buildIdentityMeta(node *basetypes.Node, key string) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	identity, _ := node.Meta[key].(string)
	return strings.TrimSpace(identity)
}

func projectAccessIdentity(node *basetypes.Node) string {
	if node == nil || strings.TrimSpace(node.ProjectID) == "" {
		return ""
	}
	return buildProjectAccessIdentity(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
}

func buildProjectAccessIdentity(workspaceID, repoPrefix, projectID string) string {
	identity, err := scope.BuildProjectIdentity(workspaceID, repoPrefix, projectID)
	if err != nil {
		return ""
	}
	return identity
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
func codeUnitResolverFor(languageName string) codeUnitResolver {
	switch strings.ToLower(languageName) {
	case basetypes.LanguageGo:
		return codeUnitResolverFunc(resolveGoCodeUnit)
	case basetypes.LanguageJava, basetypes.LanguageKotlin, basetypes.LanguageCSharp, basetypes.LanguagePHP:
		return codeUnitResolverFunc(resolveNamespaceCodeUnit)
	case basetypes.LanguageRust:
		return codeUnitResolverFunc(language.ResolveRustCodeUnit)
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
