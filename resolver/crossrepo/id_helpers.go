package crossrepo

import (
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

func toNodeSymbolName(toNode basetypes.ToNode) string {
	if toNode.Name != "" {
		return toNode.Name
	}
	return toNode.Method
}
func isCanonicalUnresolvedTarget(target string) bool {
	return repoutils.IsUnresolvedTarget(target)
}
func isCanonicalExternalTarget(target string) bool {
	toNode := basetypes.ToNodeFromID(target)
	return toNode.IsResolved && toNode.Ecosys != ""
}
