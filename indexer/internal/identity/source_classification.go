package identity

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// ClassifyDiscoveredFile applies ownership proven by manifest/member discovery.
// Parser declarations carry their own ownership; this boundary handles files only.
func ClassifyDiscoveredFile(node *basetypes.Node) {
	if node == nil || node.Kind != basetypes.KindFile ||
		node.ModuleClass != basetypes.ModuleUnknown ||
		node.DeclarationOrigin != basetypes.DeclarationSource || basetypes.IsExternalNode(node) {
		return
	}
	file := ScopedFilePath(node.FilePath)
	if file == "" || path.IsAbs(file) || file == ".." || strings.HasPrefix(file, "../") || strings.Contains(file, ":") {
		return
	}
	node.ModuleClass = basetypes.ModuleLocalProject
}
