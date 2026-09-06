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
}

func codeUnitModuleID(node *basetypes.Node) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	moduleID, _ := node.Meta[basetypes.MetaModuleName].(string)
	return strings.TrimSpace(moduleID)
}

func codeUnitCoordinates(node *basetypes.Node) (string, string) {
	filePath := path.Clean(strings.TrimSpace(node.FilePath))
	pkgName := strings.TrimSpace(node.PkgName)
	switch strings.ToLower(node.Language) {
	case basetypes.LanguageGo:
		return basetypes.CodeUnitKindPackage, path.Dir(filePath)
	case basetypes.LanguageJava, basetypes.LanguageKotlin, basetypes.LanguageCSharp, basetypes.LanguagePHP:
		if pkgName != "" {
			return basetypes.CodeUnitKindNamespace, strings.ReplaceAll(pkgName, ".", "/")
		}
		return basetypes.CodeUnitKindNamespace, path.Dir(filePath)
	case basetypes.LanguageRust:
		base := path.Base(filePath)
		if base == "lib.rs" || base == "main.rs" {
			return basetypes.CodeUnitKindCrate, path.Dir(filePath)
		}
		if base == "mod.rs" {
			return basetypes.CodeUnitKindModule, path.Dir(filePath)
		}
		return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
	case basetypes.LanguageC, basetypes.LanguageCpp:
		switch strings.ToLower(path.Ext(filePath)) {
		case ".h", ".hh", ".hpp", ".hxx":
			return basetypes.CodeUnitKindHeader, sourceModulePath(filePath)
		default:
			return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
		}
	case basetypes.LanguagePython, basetypes.LanguageJavaScript, basetypes.LanguageTypeScript:
		if strings.EqualFold(node.Language, basetypes.LanguagePython) && path.Base(filePath) == "__init__.py" {
			return basetypes.CodeUnitKindPackage, path.Dir(filePath)
		}
		return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
	default:
		if pkgName != "" {
			return basetypes.CodeUnitKindPackage, pkgName
		}
		return basetypes.CodeUnitKindModule, sourceModulePath(filePath)
	}
}

func sourceModulePath(filePath string) string {
	ext := path.Ext(filePath)
	return strings.TrimSuffix(filePath, ext)
}
