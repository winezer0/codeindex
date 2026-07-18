// Package imports resolves import paths to module nodes.
package imports

import "github.com/winezer0/parser/basetypes"

func parseImportTarget(target string) (string, bool) {
	toNode := basetypes.ParseToNode(target)
	if (toNode.Name != "" || toNode.PkgName != "") && !toNode.IsResolved && toNode.NodeKind == basetypes.KindImport {
		if toNode.PkgName != "" {
			return toNode.PkgName, true
		}
		return toNode.Name, true
	}
	const importPrefix = "import::"
	if len(target) > len(importPrefix) && target[:len(importPrefix)] == importPrefix {
		return target[len(importPrefix):], true
	}
	return "", false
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
