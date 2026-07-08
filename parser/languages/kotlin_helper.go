package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Helpers --------------------------------------------------------

// kotlinMemberOwner describes the container a declaration belongs to.
// For a plain class/object method, name is the type name and
// companionName is empty. For a companion-object member, name is the
// ENCLOSING class (so `Foo.create()` resolves to the companion's
// create) and companionName carries the companion's declared name —
// empty for an anonymous `companion object`, the identifier for a named
// one like `companion object Factory`.
type kotlinMemberOwner struct {
	name          string // enclosing type/object name
	kind          string // "class_declaration" | "object_declaration"
	companion     bool   // member lives in a companion object
	companionName string // declared companion name, "" if anonymous
}

// kotlinResolveMemberOwner walks up from a declaration to find its
// container. It transparently sees through a companion_object wrapper:
// `class Foo { companion object Factory { fun create() {} } }` resolves
// the owner of create to Foo while recording companion=true and
// companionName="Factory". This is what makes `Foo.create()` (static
// dispatch on the type) discoverable.
func kotlinResolveMemberOwner(fn *sitter.Node, src []byte) kotlinMemberOwner {
	if fn == nil {
		return kotlinMemberOwner{}
	}
	parent := fn.Parent()
	if parent == nil || parent.Type() != "class_body" {
		return kotlinMemberOwner{}
	}
	grand := parent.Parent()
	if grand == nil {
		return kotlinMemberOwner{}
	}

	// Companion-object member: `class Foo { companion object [Name] { ... } }`.
	// The grandparent is the companion_object; its enclosing class is two
	// more levels up (class_body → class_declaration / object_declaration).
	if grand.Type() == "companion_object" {
		companionName := kotlinTypeIdentifierChild(grand, src)
		outerBody := grand.Parent()
		if outerBody == nil || outerBody.Type() != "class_body" {
			return kotlinMemberOwner{}
		}
		outer := outerBody.Parent()
		if outer == nil {
			return kotlinMemberOwner{}
		}
		otype := outer.Type()
		if otype != "class_declaration" && otype != "object_declaration" {
			return kotlinMemberOwner{}
		}
		name := kotlinTypeIdentifierChild(outer, src)
		if name == "" {
			return kotlinMemberOwner{}
		}
		return kotlinMemberOwner{
			name:          name,
			kind:          otype,
			companion:     true,
			companionName: companionName,
		}
	}

	gtype := grand.Type()
	if gtype != "class_declaration" && gtype != "object_declaration" {
		return kotlinMemberOwner{}
	}
	name := kotlinTypeIdentifierChild(grand, src)
	if name == "" {
		return kotlinMemberOwner{}
	}
	return kotlinMemberOwner{name: name, kind: gtype}
}

// kotlinTypeIdentifierChild returns the first type_identifier child of
// node (the declared name of a class/object/companion), or "" when the
// node is anonymous.
func kotlinTypeIdentifierChild(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		ch := node.Child(i)
		if ch != nil && ch.Type() == "type_identifier" {
			return ch.Content(src)
		}
	}
	return ""
}

// kotlinCollectTypeNames returns the set of receiver strings that name a
// type for the purpose of static (companion-object) dispatch: every
// class / object / interface name, plus the `Type.Companion` aliases
// emitted for named companion objects (so `Bar.Factory.thing()` lands on
// the alias method's receiver). The companion alias receivers are read
// back from the alias method nodes' Meta["receiver"].
func kotlinCollectTypeNames(result *basetypes.ExtractionResult) map[string]bool {
	names := map[string]bool{}
	for _, n := range result.Nodes {
		switch n.Kind {
		case basetypes.KindType, basetypes.KindInterface:
			if n.Name != "" {
				names[n.Name] = true
			}
		case basetypes.KindMethod:
			if n.Meta == nil {
				continue
			}
			if alias, _ := n.Meta["companion_alias"].(bool); !alias {
				continue
			}
			if recv, _ := n.Meta["receiver"].(string); recv != "" {
				names[recv] = true
			}
		}
	}
	return names
}

// emitKotlinCompanionProperty emits one member node for a property
// declared inside a companion object, attributed to the enclosing type
// so `Foo.NAME` is discoverable. A `const`-modified property is a
// KindConstant; a plain `val`/`var` is a KindField. Both carry
// Meta["receiver"] = <enclosing type> and Meta["static"] = true. For a
// named companion an alias member (`Type.Companion.NAME`) is added too.
func emitKotlinCompanionProperty(p kotlinDeferredProperty, owner kotlinMemberOwner, filePath string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	kind := basetypes.KindField
	if kotlinPropertyIsConst(p.defNode, src) {
		kind = basetypes.KindConstant
	}
	emit := func(recv string) {
		id := filePath + "::" + recv + "." + p.name
		if seen[id] {
			return
		}
		seen[id] = true
		meta := map[string]any{
			"receiver":  recv,
			"static":    true,
			"companion": true,
		}
		if owner.companionName != "" {
			meta["companion_name"] = owner.companionName
		}
		ownerID := filePath + "::" + owner.name
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: kind, Name: p.name,
			FilePath: filePath, StartLine: p.line, EndLine: p.endLine,
			Language: "kotlin",
			Meta:     meta,
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: id, To: ownerID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: p.line,
		})
	}
	emit(owner.name)
	if owner.companionName != "" {
		emit(owner.name + "." + owner.companionName)
	}
}

// kotlinPropertyIsConst reports whether a property_declaration carries a
// `const` modifier.
func kotlinPropertyIsConst(decl *sitter.Node, src []byte) bool {
	if decl == nil {
		return false
	}
	for i := 0; i < int(decl.ChildCount()); i++ {
		c := decl.Child(i)
		if c == nil || c.Type() != "modifiers" {
			continue
		}
		for j := 0; j < int(c.ChildCount()); j++ {
			tok := c.Child(j)
			if tok == nil {
				continue
			}
			if strings.TrimSpace(tok.Content(src)) == "const" {
				return true
			}
		}
	}
	return false
}

// collectKotlinLambdaScopes walks the tree for lambda_literal nodes and
// records, for each, the parameter names it binds plus the line span of
// its body. Explicit params come from the `lambda_parameters` child
// (`{ a, b -> ... }`); a lambda with no declared params implicitly binds
// `it` (`list.forEach { println(it) }`). These scopes let the call
// resolver recognise that a member call whose receiver is a lambda
// parameter is locally bound, so it is not mis-resolved against the
// outer type environment.
func collectKotlinLambdaScopes(root *sitter.Node, src []byte) []kotlinLambdaScope {
	var scopes []kotlinLambdaScope
	walkNodes(root, func(n *sitter.Node) {
		if n == nil || n.Type() != "lambda_literal" {
			return
		}
		params := map[string]bool{}
		hasExplicit := false
		for i := 0; i < int(n.ChildCount()); i++ {
			ch := n.Child(i)
			if ch == nil || ch.Type() != "lambda_parameters" {
				continue
			}
			hasExplicit = true
			// lambda_parameters → variable_declaration → simple_identifier,
			// possibly several (destructuring / multi-param).
			walkNodes(ch, func(p *sitter.Node) {
				if p != nil && p.Type() == "simple_identifier" {
					params[p.Content(src)] = true
				}
			})
		}
		if !hasExplicit {
			// No declared params: the implicit single parameter `it`.
			params["it"] = true
		}
		if len(params) == 0 {
			return
		}
		scopes = append(scopes, kotlinLambdaScope{
			params:    params,
			startLine: int(n.StartPoint().Row) + 1,
			endLine:   int(n.EndPoint().Row) + 1,
		})
	})
	return scopes
}

// kotlinReceiverIsLambdaParam reports whether the head identifier of a
// receiver expression names a lambda parameter that is in scope at the
// call's line. The head is the first dotted segment, so both `it` and
// `item` (in `item.x`) are caught.
func kotlinReceiverIsLambdaParam(scopes []kotlinLambdaScope, receiver string, line int) bool {
	head := receiver
	if idx := strings.IndexByte(head, '.'); idx >= 0 {
		head = head[:idx]
	}
	if idx := strings.IndexByte(head, '('); idx >= 0 {
		head = head[:idx]
	}
	head = strings.TrimSpace(head)
	if head == "" {
		return false
	}
	for _, s := range scopes {
		if line < s.startLine || line > s.endLine {
			continue
		}
		if s.params[head] {
			return true
		}
	}
	return false
}

// normalizeKotlinTypeName strips generics and nullable markers from a Kotlin type name.
func normalizeKotlinTypeName(t string) string {
	t = strings.TrimSpace(t)
	// Remove nullable suffix.
	t = strings.TrimSuffix(t, "?")
	// Remove generics.
	if idx := strings.Index(t, "<"); idx > 0 {
		t = t[:idx]
	}
	// Skip Kotlin primitives.
	switch t {
	case "Int", "Long", "Short", "Byte", "Float", "Double", "Boolean",
		"Char", "String", "Unit", "Any", "Nothing":
		return ""
	}
	if t == "" || (t[0] >= 'a' && t[0] <= 'z') {
		return ""
	}
	return t
}

// extractKotlinReturnType walks a function_declaration node to find the return type annotation.
// Kotlin functions have optional `: ReturnType` after the parameter list.
func extractKotlinReturnType(node *sitter.Node, src []byte) string {
	if node == nil {
		return ""
	}
	// Look for user_type or nullable_type child after the function_value_parameters.
	pastParams := false
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child.Type() == "function_value_parameters" {
			pastParams = true
			continue
		}
		if pastParams {
			switch child.Type() {
			case "user_type", "nullable_type":
				rawType := string(src[child.StartByte():child.EndByte()])
				if rt := normalizeKotlinTypeName(rawType); rt != "" {
					return rt
				}
			case "function_body":
				// Stop looking once we hit the body.
				return ""
			}
		}
	}
	return ""
}

// walkNodes does a depth-first walk of the tree-sitter node tree.
// Shared with other language extractors via package scope.
func walkNodes(node *sitter.Node, fn func(*sitter.Node)) {
	fn(node)
	for i := 0; i < int(node.ChildCount()); i++ {
		walkNodes(node.Child(i), fn)
	}
}
