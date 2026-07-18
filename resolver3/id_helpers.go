package resolver3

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
	if legacy, ok := parseLegacyImportTarget(target); ok {
		return legacy, true
	}
	return "", false
}

func parseLegacyImportTarget(target string) (string, bool) {
	const unresolvedImportPrefix = "UNRS::import::"
	const importPrefix = "import::"
	switch {
	case len(target) > len(unresolvedImportPrefix) && target[:len(unresolvedImportPrefix)] == unresolvedImportPrefix:
		return target[len(unresolvedImportPrefix):], true
	case len(target) > len(importPrefix) && target[:len(importPrefix)] == importPrefix:
		return target[len(importPrefix):], true
	default:
		return "", false
	}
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
	const modulePrefix = "module::"
	if len(target) > len(modulePrefix) && target[:len(modulePrefix)] == modulePrefix {
		rest := target[len(modulePrefix):]
		for i := 0; i+1 < len(rest); i++ {
			if rest[i] == ':' && rest[i+1] == ':' {
				return rest[i+2:]
			}
		}
		return rest
	}
	return ""
}
