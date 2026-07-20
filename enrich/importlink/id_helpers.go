// Package importlink 将导入路径确定性链接到文件或模块节点。
package importlink

import "github.com/winezer0/parser/basetypes"

func parseImportTarget(target string) (string, bool) {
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

func parseModulePath(target string) string {
	toNode := basetypes.ParseToNode(target)
	if toNode.NodeKind == basetypes.KindModule && toNode.PkgName != "" {
		return toNode.PkgName
	}
	return ""
}
