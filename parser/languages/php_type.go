package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// phpPropertyType returns the declared type of a property_declaration (the type
// node before the first property_element), or "".
func phpPropertyType(node *sitter.Node, src []byte) string {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		switch c.Type() {
		case "primitive_type", "named_type", "union_type", "nullable_type", "intersection_type", "optional_type", "qualified_name":
			return strings.TrimSpace(c.Content(src))
		case "property_element":
			return ""
		}
	}
	return ""
}

// phpBuiltinType reports whether a type name is a PHP builtin (no node exists
// for it, so it should not produce an unresolved type-reference edge).
func phpBuiltinType(t string) bool {
	switch strings.ToLower(strings.TrimPrefix(t, "?")) {
	case "int", "integer", "string", "bool", "boolean", "float", "double",
		"void", "array", "object", "mixed", "callable", "iterable",
		"self", "static", "parent", "never", "null", "false", "true":
		return true
	}
	return false
}

// phpReturnType returns the declared return type of a method/function (the type
// node after formal_parameters, before the body), or "".
func phpReturnType(node *sitter.Node, src []byte) string {
	seenParams := false
	for i := 0; i < int(node.NamedChildCount()); i++ {
		c := node.NamedChild(i)
		t := c.Type()
		if t == "formal_parameters" {
			seenParams = true
			continue
		}
		if !seenParams {
			continue
		}
		switch t {
		case "primitive_type", "named_type", "union_type", "nullable_type", "intersection_type", "optional_type", "qualified_name", "bottom_type":
			return strings.TrimSpace(c.Content(src))
		case "compound_statement":
			return ""
		}
	}
	return ""
}

// extractEnum emits a PHP enum (cases, backing type, and methods).
func (e *PHPExtractor) extractEnum(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
) {
	nameNode := e.findChildByFieldName(node, "name")
	if nameNode == nil {
		return
	}
	name := nameNode.Content(src)
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	startLine := int(node.StartPoint().Row) + 1
	meta := map[string]any{"visibility": VisibilityPublic, "kind": "enum"}
	if bt := e.findChildByType(node, "primitive_type"); bt != nil {
		meta["backing_type"] = strings.TrimSpace(bt.Content(src))
	}
	if doc := ExtractDocAbove(src, int(node.StartPoint().Row), DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: startLine, EndLine: int(node.EndPoint().Row) + 1,
		Language: "php", Meta: meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileNode.ID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	if body := e.findChildByType(node, "enum_declaration_list"); body != nil {
		e.extractPhpMembers(body, src, filePath, fileNode, result, seen, name, id)
	}
}

// extractPhpEnumCase emits one enum case as an enum member of its enum.
func (e *PHPExtractor) extractPhpEnumCase(
	node *sitter.Node, src []byte,
	filePath string, fileNode *basetypes.Node,
	result *basetypes.ExtractionResult, seen map[string]bool,
	ownerName, ownerID string,
) {
	nameNode := e.findChildByType(node, "name")
	if nameNode == nil {
		return
	}
	name := nameNode.Content(src)
	line := int(node.StartPoint().Row) + 1
	id, ok := disambiguateID(seen, filePath+"::"+ownerName+"."+name, line)
	if !ok {
		return
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindEnumMember, Name: name,
		FilePath: filePath, StartLine: line, EndLine: line, Language: "php",
		Meta: map[string]any{"enum": ownerID},
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: id, To: ownerID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: line,
	})
}
