package crossrepo

import "github.com/winezer0/parser/basetypes"

func parseImportTarget(target string) (string, bool) {
	toNode := basetypes.ParseToNode(target)
	if (toNode.Name != "" || toNode.PkgName != "") && !toNode.IsResolved {
		if toNode.NodeKind == "" || toNode.NodeKind == basetypes.KindImport {
			if toNode.PkgName != "" {
				return toNode.PkgName, true
			}
			return toNode.Name, true
		}
	}
	const importPrefix = "import::"
	if len(target) > len(importPrefix) && target[:len(importPrefix)] == importPrefix {
		return target[len(importPrefix):], true
	}
	return "", false
}

func isCanonicalUnresolvedTarget(target string) bool {
	toNode := basetypes.ParseToNode(target)
	if toNode.Name != "" && !toNode.IsResolved {
		return true
	}
	return len(target) > len(basetypes.UnresolvedNodePrefix) && target[:len(basetypes.UnresolvedNodePrefix)] == basetypes.UnresolvedNodePrefix
}

func isCanonicalExternalTarget(target string) bool {
	toNode := basetypes.ParseToNode(target)
	if toNode.IsResolved && toNode.Ecosys != "" {
		return true
	}
	return len(target) > 5 && target[:5] == "ext::"
}
