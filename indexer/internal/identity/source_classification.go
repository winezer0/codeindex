package identity

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// ClassifySourceNodes fills missing ownership on declarations emitted by a
// repository source parser. Callers must supply only the current file's parser
// output, before synthesis or endpoint materialization adds other producers.
func ClassifySourceNodes(nodes []*basetypes.Node, sourceFile string) {
	sourceFile = ScopedFilePath(sourceFile)
	if sourceFile == "" || path.IsAbs(sourceFile) || sourceFile == ".." || strings.HasPrefix(sourceFile, "../") || strings.Contains(sourceFile, ":") {
		return
	}
	for _, node := range nodes {
		if !isSourceDeclaration(node, sourceFile) {
			continue
		}
		node.ModuleClass = basetypes.ModuleLocalProject
	}
}

// ClassifyDiscoveredFile fills ownership only for a file emitted by a producer
// with an explicit discovered manifest or workspace-member path.
func ClassifyDiscoveredFile(node *basetypes.Node) {
	if node == nil || node.Kind != basetypes.KindFile {
		return
	}
	ClassifySourceNodes([]*basetypes.Node{node}, node.FilePath)
}

// isSourceDeclaration requires parser provenance and the current physical file.
func isSourceDeclaration(node *basetypes.Node, sourceFile string) bool {
	if node == nil || node.ModuleClass != basetypes.ModuleUnknown ||
		node.DeclarationOrigin != basetypes.DeclarationSource ||
		basetypes.IsExternalNode(node) || ScopedFilePath(node.FilePath) != sourceFile {
		return false
	}
	// File ownership is proven by source discovery or a dedicated discovered-file
	// producer, independently of a declaration line.
	if node.Kind == basetypes.KindFile {
		return true
	}
	if !basetypes.HasSourceLocation(node) {
		return false
	}
	switch node.Kind {
	case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure,
		basetypes.KindType, basetypes.KindInterface, basetypes.KindField,
		basetypes.KindVariable, basetypes.KindConstant, basetypes.KindEnumMember,
		basetypes.KindParam, basetypes.KindLocal, basetypes.KindGenericParam,
		basetypes.KindMacro:
		return true
	default:
		return false
	}
}
