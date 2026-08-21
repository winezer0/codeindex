package resolver

import (
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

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

func toNodeSymbolName(toNode basetypes.ToNode) string {
	if toNode.Name != "" {
		return toNode.Name
	}
	return toNode.Method
}

func isCanonicalUnresolvedTarget(target string) bool {
	return repoutils.IsUnresolvedTarget(target)
}

func parseModulePath(target string) string {
	toNode := basetypes.ParseToNode(target)
	if toNode.NodeKind == basetypes.KindModule && toNode.PkgName != "" {
		return toNode.PkgName
	}
	return ""
}
