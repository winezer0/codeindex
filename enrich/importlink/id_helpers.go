// Package importlink deterministically links import paths to file or module nodes.
package importlink

import "github.com/winezer0/parser/basetypes"

// ParseImportTarget 解析统一 ToNode import ID。
func ParseImportTarget(target string) (string, bool) {
	toNode := basetypes.ParseToNode(target)
	if toNode.Name == "" && toNode.PkgName == "" {
		return "", false
	}
	if toNode.NodeKind != "" && toNode.NodeKind != basetypes.KindImport {
		return "", false
	}
	if toNode.PkgName != "" {
		return toNode.PkgName, true
	}
	return toNode.Name, true
}

func parseImportTarget(target string) (string, bool) {
	return ParseImportTarget(target)
}

func parseModulePath(target string) string {
	toNode := basetypes.ParseToNode(target)
	if toNode.NodeKind == basetypes.KindModule && toNode.PkgName != "" {
		return toNode.PkgName
	}
	return ""
}
