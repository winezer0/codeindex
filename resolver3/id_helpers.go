package resolver3

import "github.com/winezer0/parser/basetypes"

func parseImportTarget(target string) (string, bool) {
	toNode := basetypes.ParseToNode(target)
	if toNode.IsResolved || (toNode.Name == "" && toNode.PkgName == "") {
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

func isCanonicalUnresolvedTarget(target string) bool {
	toNode := basetypes.ParseToNode(target)
	if toNode.Name != "" && !toNode.IsResolved {
		return true
	}
	return len(target) > len(basetypes.UnresolvedNodePrefix) && target[:len(basetypes.UnresolvedNodePrefix)] == basetypes.UnresolvedNodePrefix
}

func parseModulePath(target string) string {
	toNode := basetypes.ParseToNode(target)
	if toNode.NodeKind == basetypes.KindModule && toNode.PkgName != "" {
		return toNode.PkgName
	}
	return ""
}
