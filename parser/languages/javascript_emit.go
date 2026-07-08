package languages

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- Per-match emit helpers -----------------------------------------

func (e *JavaScriptExtractor) emitFunction(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seenIDs map[string]bool) {
	name := m.Captures["func.name"].Text
	def := m.Captures["func.def"]
	id, ok := disambiguateID(seenIDs, filePath+"::"+name, def.StartLine+1)
	if !ok {
		return
	}
	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript", Meta: map[string]any{"signature": fmt.Sprintf("function %s()", name)},
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	if body := tsFunctionBody(def.Node); body != nil {
		StampFunctionMetrics(node, body, "javascript")
		emitJSXRenderEdges(id, body, src, filePath, result)
	}
}

func (e *JavaScriptExtractor) emitArrow(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, arrowNames map[string]bool, seenIDs map[string]bool) {
	name := m.Captures["arrow.name"].Text
	def := m.Captures["arrow.def"]
	arrowNames[name] = true
	id, ok := disambiguateID(seenIDs, filePath+"::"+name, def.StartLine+1)
	if !ok {
		return
	}
	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript", Meta: map[string]any{"signature": fmt.Sprintf("const %s = () =>", name)},
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	if arrow := jsArrowFunctionFromDef(def.Node); arrow != nil {
		// Walk the lexical_declaration down to the arrow_function body. The
		// query captures `arrow.def` at the lexical-declaration level
		// (because that's where the binding-name + arrow association lives)
		// so the body isn't directly captured. JSX child rendering edges
		// come from inside the arrow's body or expression.
		body := arrow.ChildByFieldName("body")
		if body == nil {
			body = arrow
		}
		StampFunctionMetrics(node, body, "javascript")
		emitJSXRenderEdges(id, body, src, filePath, result)
	}
}

// jsArrowFunctionFromDef descends a lexical_declaration captured at
// arrow.def and returns the arrow_function node it wraps. Returns nil
// when the structure differs (e.g. the value isn't actually an arrow).
func jsArrowFunctionFromDef(def *sitter.Node) *sitter.Node {
	if def == nil {
		return nil
	}
	for i := 0; i < int(def.NamedChildCount()); i++ {
		c := def.NamedChild(i)
		if c == nil || c.Type() != "variable_declarator" {
			continue
		}
		v := c.ChildByFieldName("value")
		if v != nil && v.Type() == "arrow_function" {
			return v
		}
	}
	return nil
}

func (e *JavaScriptExtractor) emitClass(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	name := m.Captures["class.name"].Text
	def := m.Captures["class.def"]
	id := filePath + "::" + name
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript",
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	e.extractJSExtends(def.Node, src, filePath, id, result)
}

func (e *JavaScriptExtractor) extractJSExtends(
	classNode *sitter.Node, src []byte,
	filePath string, classID string,
	result *basetypes.ExtractionResult,
) {
	if classNode == nil {
		return
	}

	heritage := classNode.ChildByFieldName("extends")
	if heritage == nil {
		for i := 0; i < int(classNode.ChildCount()); i++ {
			child := classNode.Child(i)
			if child != nil && child.Type() == "class_heritage" {
				heritage = child
				break
			}
		}
	}
	if heritage == nil {
		return
	}

	var parentName string
	if heritage.Type() == "class_heritage" {
		for i := 0; i < int(heritage.NamedChildCount()); i++ {
			child := heritage.NamedChild(i)
			if child != nil {
				parentName = child.Content(src)
				break
			}
		}
	} else {
		parentName = heritage.Content(src)
		// Direct extends node
	}

	parentName = jsExtendsTargetName(parentName)
	if parentName == "" {
		return
	}

	parentID := filePath + "::" + parentName
	// Remove any generic parameters
	if idx := strings.Index(parentName, "<"); idx >= 0 {
		parentName = parentName[:idx]
	}
	parentName = strings.TrimSpace(parentName)

	// Create extends edge
	if !isJSNodeDefined(result, parentID) {
		parentID = "unresolved::" + parentName
	}

	line := int(classNode.StartPoint().Row) + 1
	result.Edges = append(result.Edges, &basetypes.Edge{
		From:     classID,
		To:       parentID,
		Kind:     basetypes.EdgeExtends,
		FilePath: filePath,
		Line:     line,
	})
}

// isJSNodeDefined checks if a node ID is already defined in the result
func isJSNodeDefined(result *basetypes.ExtractionResult, nodeID string) bool {
	for _, node := range result.Nodes {
		if node.ID == nodeID {
			return true
		}
	}
	return false
}

// emitAnonymousArrow emits an anonymous arrow function used as a callback
// e.g., app.get('/route', (req, res) => { ... })
func (e *JavaScriptExtractor) emitAnonymousArrow(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seenIDs map[string]bool) {
	arrowDef := m.Captures["anon_arrow.def"]
	if arrowDef == nil {
		return
	}

	startLine := int(arrowDef.StartLine) + 1
	endLine := int(arrowDef.EndLine) + 1

	id, ok := disambiguateID(seenIDs, filePath+"::anon_arrow_"+fmt.Sprint(startLine), startLine)
	// Generate a unique ID based on line number
	if !ok {
		return
	}

	funcName := "anonymous"
	// Try to get parent call context for better naming
	parent := arrowDef.Node.Parent()
	if parent != nil {
		if parent.Type() == "arguments" {
			// Check if it's a call like app.get('/route', ...)
			callNode := parent.Parent()
			if callNode != nil && callNode.Type() == "call_expression" {
				funcNode := callNode.ChildByFieldName("function")
				if funcNode != nil {
					if funcNode.Type() == "member_expression" {
						prop := funcNode.ChildByFieldName("property")
						if prop != nil {
							funcName = prop.Content(src)
						}
					} else if funcNode.Type() == "identifier" {
						funcName = funcNode.Content(src)
					}
				}
			}
		}
	}

	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: funcName,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "javascript", Meta: map[string]any{
			"signature": fmt.Sprintf("() => /* anonymous callback */"),
			"anonymous": true,
			"callback":  true,
		},
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})

	body := arrowDef.Node.ChildByFieldName("body")
	// Extract body for metrics
	if body == nil {
		body = arrowDef.Node
	}
	StampFunctionMetrics(node, body, "javascript")
}

// emitAnonymousArrowPair emits an anonymous arrow function as an object property
// e.g., { handler: (req, res) => { ... } }
func (e *JavaScriptExtractor) emitAnonymousArrowPair(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seenIDs map[string]bool) (owner, member, id string) {
	arrowDef := m.Captures["anon_arrow_pair.def"]
	keyCap := m.Captures["anon_arrow_pair.key"]

	if arrowDef == nil || keyCap == nil {
		return "", "", ""
	}

	memberName := keyCap.Text
	startLine := int(arrowDef.StartLine) + 1
	endLine := int(arrowDef.EndLine) + 1

	owner = jsFindObjectOwner(arrowDef.Node, src)
	// Find the object literal owner

	id = filePath + "::" + owner + "." + memberName
	if seenIDs[id] {
		id = filePath + "::" + owner + "." + memberName + "_L" + fmt.Sprint(startLine)
	}
	seenIDs[id] = true

	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: memberName,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "javascript", Meta: map[string]any{
			"signature": fmt.Sprintf("%s: () =>", memberName),
			"owner":     owner,
		},
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})

	body := arrowDef.Node.ChildByFieldName("body")
	// Extract body for metrics
	if body == nil {
		body = arrowDef.Node
	}
	StampFunctionMetrics(node, body, "javascript")

	return owner, memberName, id
}

// jsFindObjectOwner finds the object literal owner name for a pair node
func jsFindObjectOwner(pairNode *sitter.Node, src []byte) string {
	node := pairNode.Parent()
	// Walk up to find the variable declaration or assignment
	for node != nil {
		if node.Type() == "variable_declarator" {
			// Check for const obj = { ... }
			nameNode := node.ChildByFieldName("name")
			if nameNode != nil {
				return nameNode.Content(src)
			}
		}
		if node.Type() == "assignment_expression" {
			// Check for obj = { ... }
			left := node.ChildByFieldName("left")
			if left != nil && left.Type() == "identifier" {
				return left.Content(src)
			}
		}
		node = node.Parent()
	}
	return "anonymous"
}

// emitMethod walks up to the enclosing class_declaration and emits the
// method with a MemberOf edge. Mirrors the legacy per-class
// extractMethods re-run of jsQMethod. Method shorthand inside an object
// literal — `const api = { process() {...} }` — also parses as a
// `method_definition` (its container is an `object`, not a
// `class_declaration`); those are routed to emitObjectLiteralMethod so
// they get a real KindFunction node instead of being silently dropped.
// The returned (owner, member, id) triple is non-empty only for an
// object-literal shorthand and lets Extract register the member so a
// later `owner.method()` call resolves to it directly.
func (e *JavaScriptExtractor) emitMethod(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seenIDs map[string]bool) (owner, member, id string) {
	def := m.Captures["method.def"]
	classNode := findEnclosingJSContainer(def.Node, "class_declaration")
	if classNode == nil {
		return e.emitObjectLiteralMethod(m, filePath, fileID, src, result)
	}
	nameNode := classNode.ChildByFieldName("name")
	if nameNode == nil {
		return "", "", ""
	}
	className := nameNode.Content(src)
	name := m.Captures["method.name"].Text
	classID := filePath + "::" + className
	methodID, methodOK := disambiguateID(seenIDs, filePath+"::"+className+"."+name, def.StartLine+1)
	if !methodOK {
		return "", "", ""
	}
	node := &basetypes.Node{
		ID: methodID, Kind: basetypes.KindMethod, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript",
	}
	if body := tsFunctionBody(def.Node); body != nil {
		StampFunctionMetrics(node, body, "javascript")
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: methodID, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: def.StartLine + 1,
	})
	return "", "", ""
}

// emitClassArrowField emits an arrow-valued class field — `handleClick = () =>
// {…}` — as a callable method of its class, so it appears in the call graph
// like a regular method rather than vanishing as a plain field.
func (e *JavaScriptExtractor) emitClassArrowField(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	def := m.Captures["classarrow.def"]
	classNode := findEnclosingJSContainer(def.Node, "class_declaration")
	if classNode == nil {
		return
	}
	nameNode := classNode.ChildByFieldName("name")
	if nameNode == nil {
		return
	}
	className := nameNode.Content(src)
	name := m.Captures["classarrow.name"].Text
	classID := filePath + "::" + className
	methodID := filePath + "::" + className + "." + name
	node := &basetypes.Node{
		ID: methodID, Kind: basetypes.KindMethod, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript",
	}
	if arrow := def.Node.ChildByFieldName("value"); arrow != nil {
		if body := tsFunctionBody(arrow); body != nil {
			StampFunctionMetrics(node, body, "javascript")
		}
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: methodID, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: def.StartLine + 1,
	})
}

// emitObjectLiteralMethod handles method shorthand inside an object
// literal — `export const api = { process() {...} }`. tree-sitter
// parses `process()` as a `method_definition` whose container is an
// `object`, so emitMethod's class walk finds nothing; without this the
// shorthand method has no graph node and a call `api.process()` either
// resolves to nothing or — worse — to an unrelated free `process`
// function elsewhere in the repo. The node is named `<owner>.<method>`,
// matching the object-arrow-field convention. Returns (owner, member,
// id) when the owner is a top-level `const owner = { ... }` binding;
// empty strings for an inline / anonymous object.
func (e *JavaScriptExtractor) emitObjectLiteralMethod(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) (owner, member, id string) {
	def := m.Captures["method.def"]
	if def.Node == nil {
		return "", "", ""
	}
	parent := def.Node.Parent()
	if parent == nil || parent.Type() != "object" {
		return "", "", ""
	}
	member = m.Captures["method.name"].Text
	if member == "" {
		return "", "", ""
	}
	owner = jsObjectOwnerName(def.Node, src)
	storeFactory := ""
	if owner == "" || jsIsStoreOptionKey(owner) {
		if b, _, ok := jsStoreFactoryBinding(def.Node, src); ok {
			owner, storeFactory = b, b
		}
	}
	name := member
	if owner != "" {
		name = owner + "." + member
	}
	id = fmt.Sprintf("%s::%s@%d", filePath, name, def.StartLine+1)
	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript", Meta: map[string]any{"signature": fmt.Sprintf("%s()", name)},
	}
	if storeFactory != "" {
		node.Meta["store_factory"] = storeFactory
		node.Meta["store_member"] = member
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	if body := tsFunctionBody(def.Node); body != nil {
		StampFunctionMetrics(node, body, "javascript")
		emitJSXRenderEdges(id, body, src, filePath, result)
	}
	if owner == "" {
		return "", "", ""
	}
	return owner, member, id
}

// emitObjectArrowField handles the `pair → property_identifier →
// arrow_function` shape inside an object literal —
// `export const api = { health: () => ... }`. Without this, calls
// inside the arrow body have no enclosing function for findEnclosingFunc
// to attribute them to, so EdgeCalls is silently dropped; and a
// `api.health()` call can mis-bind to an unrelated free `health`.
func (e *JavaScriptExtractor) emitObjectArrowField(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) (owner, member, id string) {
	def := m.Captures["objfn.def"]
	if def.Node == nil {
		return "", "", ""
	}
	member = m.Captures["objfn.name"].Text
	if member == "" {
		return "", "", ""
	}
	owner = jsObjectOwnerName(def.Node, src)
	storeFactory := ""
	if owner == "" || jsIsStoreOptionKey(owner) {
		if b, _, ok := jsStoreFactoryBinding(def.Node, src); ok {
			owner, storeFactory = b, b
		}
	}
	name := member
	if owner != "" {
		name = owner + "." + member
	}
	id = fmt.Sprintf("%s::%s@%d", filePath, name, def.StartLine+1)
	node := &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "javascript", Meta: map[string]any{"signature": fmt.Sprintf("%s: () =>", name)},
	}
	if storeFactory != "" {
		node.Meta["store_factory"] = storeFactory
		node.Meta["store_member"] = member
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	if arrow := def.Node.ChildByFieldName("value"); arrow != nil {
		body := arrow.ChildByFieldName("body")
		if body == nil {
			body = arrow
		}
		StampFunctionMetrics(node, body, "javascript")
		emitJSXRenderEdges(id, body, src, filePath, result)
	}
	if owner == "" {
		return "", "", ""
	}
	return owner, member, id
}

// jsObjectOwnerName walks up from an object-literal member node looking
// for the nearest enclosing name to qualify the member with — the
// binding name of a `const owner = { ... }` declaration or the left
// side of an `owner = { ... }` assignment, or the key of an enclosing
// `pair` for a nested object. Returns "" when no such name is reachable
// (e.g. an inline object passed as an argument) or when a function /
// class / program boundary is crossed first.
func jsObjectOwnerName(member *sitter.Node, src []byte) string {
	if member == nil {
		return ""
	}
	for cur := member.Parent(); cur != nil; cur = cur.Parent() {
		switch cur.Type() {
		case "variable_declarator":
			if name := cur.ChildByFieldName("name"); name != nil && name.Type() == "identifier" {
				return name.Content(src)
			}
			return ""
		case "assignment_expression":
			if left := cur.ChildByFieldName("left"); left != nil && left.Type() == "identifier" {
				return left.Content(src)
			}
			return ""
		case "pair":
			if k := cur.ChildByFieldName("key"); k != nil && k.Type() == "property_identifier" {
				return k.Content(src)
			}
		case "program", "class_body", "function_declaration",
			"method_definition", "arrow_function", "function_expression":
			return ""
		}
	}
	return ""
}

func (e *JavaScriptExtractor) emitImport(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	importPath := m.Captures["import.path"].Text
	def := m.Captures["import.def"]
	line := def.StartLine + 1
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + importPath,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
	})
	if def.Node != nil {
		// Per-binding edges (`import { a, b as c }`) on top of the module edge.
		emitJSPerBindingImports(def.Node, importPath, fileID, filePath, src, result)
	}
}

func (e *JavaScriptExtractor) emitReExport(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	// emitReExport records the alias-aware re-export edges for an
	// `export ... from "mod"` statement (the barrel-file forwarding form).
	def := m.Captures["reexport.def"]
	if def.Node == nil {
		return
	}
	importPath := m.Captures["reexport.path"].Text
	emitJSReExport(def.Node, importPath, fileID, filePath, src, result)
}

func (e *JavaScriptExtractor) emitRequire(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult) {
	if m.Captures["req.name"].Text != "require" {
		return
	}
	reqPath := m.Captures["req.path"].Text
	line := m.Captures["req.def"].StartLine + 1
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + reqPath,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
	})
}
