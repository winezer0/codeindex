package identity

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// ClassifySourceCallables fills missing ownership on declarations emitted by a
// repository source parser. Callers must supply only the current file's parser
// output, before synthesis or endpoint materialization adds other producers.
func ClassifySourceCallables(nodes []*basetypes.Node, sourceFile string) {
	sourceFile = ScopedFilePath(sourceFile)
	if sourceFile == "" || path.IsAbs(sourceFile) || sourceFile == ".." || strings.HasPrefix(sourceFile, "../") || strings.Contains(sourceFile, ":") {
		return
	}
	for _, node := range nodes {
		if !isSourceCallable(node, sourceFile) {
			continue
		}
		node.ModuleClass = basetypes.ModuleLocalProject
	}
}

// isSourceCallable requires parser provenance plus a matching real declaration.
func isSourceCallable(node *basetypes.Node, sourceFile string) bool {
	return node != nil &&
		(node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod) &&
		node.ModuleClass == basetypes.ModuleUnknown &&
		node.DeclarationOrigin == basetypes.DeclarationSource &&
		!basetypes.IsExternalNode(node) &&
		basetypes.HasSourceLocation(node) &&
		ScopedFilePath(node.FilePath) == sourceFile
}
