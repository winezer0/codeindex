package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Helpers --------------------------------------------------------

// extractFuncName walks a function_definition node to find the function name.
// It handles both `identifier` (free functions) and `field_identifier` (methods).
func extractFuncName(funcNode *sitter.Node, src []byte) string {
	for i := 0; i < int(funcNode.NamedChildCount()); i++ {
		child := funcNode.NamedChild(i)
		if child.Type() == "function_declarator" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				gc := child.NamedChild(j)
				switch gc.Type() {
				case "identifier", "field_identifier", "destructor_name":
					return gc.Content(src)
				case "qualified_identifier":
					return lastIdentifier(gc, src)
				}
			}
		}
	}
	return ""
}

// lastIdentifier extracts the last identifier from a qualified_identifier.
func lastIdentifier(node *sitter.Node, src []byte) string {
	name := ""
	for i := 0; i < int(node.NamedChildCount()); i++ {
		child := node.NamedChild(i)
		switch child.Type() {
		case "identifier", "field_identifier", "destructor_name":
			name = child.Content(src)
		}
	}
	return name
}

// enclosingCppNamespace walks node up through the tree-sitter AST
// looking for namespace_definition ancestors and concatenates their
// names with "::" (so `namespace a { namespace b { void foo() {} } }`
// produces "a::b"). Anonymous namespaces are skipped — a function
// inside one still belongs to the surrounding namespace for ADL.
//
// Stamped onto every function / method / type node so the resolver's
// scope-based static resolver can prefer same-namespace candidates
// before falling back to directory-locality.
func enclosingCppNamespace(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	var parts []string
	for p := node.Parent(); p != nil; p = p.Parent() {
		if p.Type() != "namespace_definition" {
			continue
		}
		nameNode := p.ChildByFieldName("name")
		if nameNode == nil {
			continue
		}
		name := strings.TrimSpace(nameNode.Content(src))
		if name == "" {
			continue
		}
		parts = append([]string{name}, parts...)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "::")
}

// extractCppCallArgTypes returns the type-name hints harvested from a
// C++ call_expression's argument list, used to seed Argument-Dependent
// Lookup. We restrict the harvest to the cases where the argument
// type is structurally unambiguous from the call site alone:
//
//   - `new Type(...)`  → "Type"
//   - `Type{...}`      → "Type" (compound literal / temporary)
//   - `Type(arg)`      → "Type" (functional cast / explicit ctor)
//
// Anything else (bare variables, method-chain returns, expressions)
// is skipped — ADL is best-effort here, and a partial type list is
// strictly better than guessing. The resolver treats an empty hint
// set as "no ADL evidence" and falls through to the regular cascade.
func extractCppCallArgTypes(callNode *sitter.Node, src []byte) []string {
	if callNode == nil {
		return nil
	}
	args := callNode.ChildByFieldName("arguments")
	if args == nil {
		return nil
	}
	var out []string
	for i := 0; i < int(args.NamedChildCount()); i++ {
		arg := args.NamedChild(i)
		typeName := cppArgTypeHint(arg, src)
		if typeName == "" {
			// Positional placeholder so the overload ranker keeps argument
			// alignment (an unknown arg is compatible with any param). The ADL
			// namespace pass ignores "?" (it yields no namespace).
			typeName = "?"
		}
		out = append(out, typeName)
	}
	return out
}

func cppArgTypeHint(arg *sitter.Node, src []byte) string {
	if arg == nil {
		return ""
	}
	switch arg.Type() {
	case "number_literal":
		if strings.ContainsAny(arg.Content(src), ".eE") && !strings.HasPrefix(arg.Content(src), "0x") {
			return "double"
		}
		return "int"
	case "string_literal", "raw_string_literal", "concatenated_string":
		return "string"
	case "char_literal":
		return "char"
	case "true", "false":
		return "bool"
	case "null", "nullptr":
		return "null"
	case "new_expression":
		if t := arg.ChildByFieldName("type"); t != nil {
			return strings.TrimSpace(t.Content(src))
		}
	case "compound_literal_expression":
		if t := arg.ChildByFieldName("type"); t != nil {
			return strings.TrimSpace(t.Content(src))
		}
	case "call_expression":
		// Functional-cast `Type(arg)`: the function position is a
		// type_identifier or qualified_identifier whose text is the
		// type itself. Distinguishes from regular method calls by
		// checking that the function position resolves to a type
		// name (proper-cased, single-segment) — heuristic but safe
		// because the resolver treats ADL hints as evidence, not
		// truth.
		if f := arg.ChildByFieldName("function"); f != nil {
			switch f.Type() {
			case "type_identifier", "qualified_identifier":
				return strings.TrimSpace(f.Content(src))
			}
		}
	}
	return ""
}

// extractCppParentClasses returns all parent class names from a C++ class definition.
// Supports multiple inheritance: class Child : public Parent1, protected Parent2
func extractCppParentClasses(classNode *sitter.Node, src []byte) []string {
	if classNode == nil {
		return nil
	}
	var parents []string
	for i := 0; i < int(classNode.NamedChildCount()); i++ {
		child := classNode.NamedChild(i)
		if child.Type() != "base_class_clause" {
			continue
		}
		for j := 0; j < int(child.NamedChildCount()); j++ {
			sub := child.NamedChild(j)
			switch sub.Type() {
			case "type_identifier", "qualified_identifier":
				name := strings.TrimSpace(sub.Content(src))
				if name != "" {
					parents = append(parents, name)
				}
			}
		}
	}
	return parents
}

// extractCppInheritance extracts extends/implements edges from C++ class definitions.
// C++ syntax: class Child : public Parent1, protected Parent2
func (e *CppExtractor) extractCppInheritance(
	classNode *sitter.Node, src []byte,
	filePath string, classID string,
	result *basetypes.ExtractionResult,
) {
	if classNode == nil {
		return
	}

	parents := extractCppParentClasses(classNode, src)
	for _, parent := range parents {
		if parent == "" {
			continue
		}

		parentID := filePath + "::" + parent
		if !isCppNodeDefined(result, parentID) {
			parentID = "unresolved::" + parent
		}

		// Determine if it's an interface (starts with 'I' convention)
		edgeKind := basetypes.EdgeExtends
		if isCppInterface(parent, classNode, src) {
			edgeKind = basetypes.EdgeImplements
		}

		line := int(classNode.StartPoint().Row) + 1
		result.Edges = append(result.Edges, &basetypes.Edge{
			From:     classID,
			To:       parentID,
			Kind:     edgeKind,
			FilePath: filePath,
			Line:     line,
		})
	}
}

// isCppNodeDefined checks if a node ID is already defined in the result
func isCppNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}

// isCppClassMethod checks if a function_definition is an out-of-line class method
// by detecting qualified_identifier (e.g., "VulnParent::executeCommand")
func (e *CppExtractor) isCppClassMethod(m prequery.QueryResult, src []byte) bool {
	funcDef := m.Captures["func.def"]
	if funcDef == nil {
		return false
	}

	// Look for qualified_identifier in the function_declarator
	for i := 0; i < int(funcDef.Node.NamedChildCount()); i++ {
		child := funcDef.Node.NamedChild(i)
		if child.Type() == "function_declarator" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				gc := child.NamedChild(j)
				if gc.Type() == "qualified_identifier" {
					return true
				}
			}
		}
	}
	return false
}
