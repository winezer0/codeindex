package identity

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/indexer/language"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
	"github.com/winezer0/parser/modelutils/callable"
)

// ApplyCodeUnitIdentity assigns one deterministic language-level unit to a node.
func ApplyCodeUnitIdentity(node *basetypes.Node) {
	if node == nil {
		return
	}
	if node.ScopeID == "" || node.Language == "" {
		materializeScopedBoundaryState(node)
		return
	}
	// A source-less external declaration belongs to the graph scope but has no
	// source code unit in that scope.
	if node.DeclarationOrigin == basetypes.DeclarationSynthetic &&
		node.ResolutionState == basetypes.ResolutionExternal &&
		!basetypes.HasSourcePath(node.FilePath) {
		node.UnitID, node.UnitKind = "", ""
		materializeScopedBoundaryState(node)
		return
	}
	kind, logicalPath := CodeUnitCoordinates(node)
	if logicalPath == "" {
		materializeScopedBoundaryState(node)
		return
	}
	node.UnitKind = kind
	moduleID := CodeUnitModuleID(node)
	node.UnitID = strings.Join([]string{node.ScopeID, node.ProjectID, langimports.CodeUnitLanguageFamily(node.Language), kind, moduleID, logicalPath}, "\x00")
	if err := resolveAccessScopes(node, logicalPath); err != nil {
		node.AccessScopeState = basetypes.AccessScopeStateIncomplete
		return
	}
	node.AccessScopeState = basetypes.AccessScopeStateComplete
	if err := callable.ValidateIndexedAccessScopes(node); err != nil {
		node.AccessScopeState = basetypes.AccessScopeStateIncomplete
	}
}

func materializeScopedBoundaryState(node *basetypes.Node) {
	if node == nil || node.ScopeID == "" || node.AccessScopeState != basetypes.AccessScopeStateParsed {
		return
	}
	node.AccessScopeState = basetypes.AccessScopeStateComplete
	for _, boundary := range callable.AccessScopes(node) {
		if boundary.Scope != basetypes.AccessScopeUnrestricted && (boundary.Identity == "" || (boundary.Scope == basetypes.AccessScopeDirectorySubtree && boundary.Root == "")) {
			node.AccessScopeState = basetypes.AccessScopeStateIncomplete
			return
		}
	}
}

// resolveAccessScopes resolves parser facts and appends language-container constraints.
func resolveAccessScopes(node *basetypes.Node, logicalPath string) error {
	boundaries := callable.AccessScopes(node)
	for index := range boundaries {
		resolveAccessScope(node, logicalPath, &boundaries[index])
	}
	if node.Language == basetypes.LanguageGo {
		if root, restricted := GoInternalAccessRoot(logicalPath); restricted {
			boundaries = append(boundaries, basetypes.AccessScopeFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: root,
				Identity: projectAccessIdentity(node), Origin: basetypes.AccessScopeOriginContainer})
		}
	}
	callable.SetAccessScopes(node, boundaries)
	return callable.NormalizeAccessScopes(node)
}

func resolveAccessScope(node *basetypes.Node, logicalPath string, boundary *basetypes.AccessScopeFact) {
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

// GoInternalAccessRoot returns the parent of the nearest enclosing internal segment.
func GoInternalAccessRoot(logicalPath string) (string, bool) {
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

// CodeUnitModuleID returns the explicit module identity attached to a node.
func CodeUnitModuleID(node *basetypes.Node) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	if node.Language == basetypes.LanguageRust && rustTargetState(node) == basetypes.RustCrateTargetResolved {
		if targetID := rustTargetID(node); targetID != "" {
			return targetID
		}
	}
	moduleID, _ := node.Meta[basetypes.MetaModuleName].(string)
	return strings.TrimSpace(moduleID)
}

func rustTargetID(node *basetypes.Node) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	targetID, _ := node.Meta[basetypes.MetaRustTargetID].(string)
	return strings.TrimSpace(targetID)
}

func rustTargetState(node *basetypes.Node) basetypes.RustCrateTargetState {
	if node == nil || node.Meta == nil {
		return ""
	}
	state, _ := node.Meta[basetypes.MetaRustTargetState].(string)
	return basetypes.RustCrateTargetState(strings.TrimSpace(state))
}

// CodeUnitCoordinates returns the language-specific unit kind and logical path.
func CodeUnitCoordinates(node *basetypes.Node) (string, string) {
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
		return basetypes.CodeUnitKindHeader, SourceModulePath(filePath)
	default:
		return basetypes.CodeUnitKindModule, SourceModulePath(filePath)
	}
}

// resolveScriptCodeUnit maps script modules and Python package initializers.
func resolveScriptCodeUnit(node *basetypes.Node) (string, string) {
	filePath := cleanNodeFilePath(node)
	if strings.EqualFold(node.Language, basetypes.LanguagePython) && path.Base(filePath) == "__init__.py" {
		return basetypes.CodeUnitKindPackage, path.Dir(filePath)
	}
	return basetypes.CodeUnitKindModule, SourceModulePath(filePath)
}

// resolveDefaultCodeUnit provides the package-or-module policy for other languages.
func resolveDefaultCodeUnit(node *basetypes.Node) (string, string) {
	filePath := path.Clean(strings.TrimSpace(node.FilePath))
	pkgName := strings.TrimSpace(node.PkgName)
	if pkgName != "" {
		return basetypes.CodeUnitKindPackage, pkgName
	}
	return basetypes.CodeUnitKindModule, SourceModulePath(filePath)
}

// cleanNodeFilePath returns one canonical slash-oriented node path.
func cleanNodeFilePath(node *basetypes.Node) string {
	return path.Clean(strings.TrimSpace(node.FilePath))
}

// SourceModulePath returns a source path without its final extension.
func SourceModulePath(filePath string) string {
	ext := path.Ext(filePath)
	return strings.TrimSuffix(filePath, ext)
}
