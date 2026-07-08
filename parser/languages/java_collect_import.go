package languages

import (
	"strings"

	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

func collectJavaImportMap(root *sitter.Node, src []byte) map[string]string {
	imports := map[string]string{}
	if root == nil {
		return imports
	}
	walkNodes(root, func(n *sitter.Node) {
		if n.Type() != "import_declaration" {
			return
		}
		var scoped *sitter.Node
		for i := 0; i < int(n.NamedChildCount()); i++ {
			c := n.NamedChild(i)
			if c.Type() == "scoped_identifier" {
				scoped = c
				break
			}
		}
		if scoped == nil {
			return
		}
		raw := strings.TrimSpace(scoped.Content(src))
		if raw == "" {
			return
		}
		importPath := strings.ReplaceAll(raw, ".", "/")
		if importPath == "" {
			return
		}
		if strings.HasSuffix(importPath, "/*") || strings.HasSuffix(importPath, ".*") {
			return
		}
		if last := strings.LastIndex(importPath, "/"); last >= 0 && last+1 < len(importPath) {
			simple := importPath[last+1:]
			if simple != "" && simple != "*" {
				imports[simple] = importPath
			}
			return
		}
		if importPath != "*" {
			imports[importPath] = importPath
		}
	})
	return imports
}
