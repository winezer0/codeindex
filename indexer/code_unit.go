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
	node.UnitID = strings.Join([]string{node.ScopeID, node.ProjectID, node.Language, kind, logicalPath}, "\x00")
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
		return basetypes.CodeUnitKindCrate, sourceModulePath(filePath)
	case basetypes.LanguageC, basetypes.LanguageCpp:
		return basetypes.CodeUnitKindHeader, sourceModulePath(filePath)
	case basetypes.LanguagePython, basetypes.LanguageJavaScript, basetypes.LanguageTypeScript:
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
