package languages

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- per-match emit helpers ------------------------------------------

func (e *TypeScriptExtractor) emitFunction(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seenIDs map[string]bool) {
	name := m.Captures["func.name"].Text
	def := m.Captures["func.def"]
	id, ok := disambiguateID(seenIDs, filePath+"::"+name, def.StartLine+1)
	if !ok {
		return
	}
	meta := map[string]any{"signature": fmt.Sprintf("function %s()", name)}
	docRow, exported := tsDocStartRow(def)
	if doc := ExtractDocAbove(src, docRow, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsTopLevelVisibility(exported)
	if tp := tsTypeParams(def.Node, src); len(tp) > 0 {
		meta["type_params"] = tp
	}
	if body := tsFunctionBody(def.Node); body != nil {
		c, cg, ld := BodyComplexityMetrics(body, "typescript")
		ApplyComplexityMeta(meta, c, cg, ld)
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	emitTSFunctionShape(id, def.Node, src, filePath, def.StartLine+1, result)
	emitTSThrowsEdges(def.Node, src, id, filePath, result)
	// JSX child-component attribution — emits EdgeRendersChild for
	// every uppercase-first-letter element rendered inside the body.
	if body := tsFunctionBody(def.Node); body != nil {
		emitJSXRenderEdges(id, body, src, filePath, result)
	}
}

// tsFunctionBody returns the statement_block child of a function or
// method declaration, or nil for abstract members.
func tsFunctionBody(decl *sitter.Node) *sitter.Node {
	if decl == nil {
		return nil
	}
	if b := decl.ChildByFieldName("body"); b != nil {
		return b
	}
	for i := 0; i < int(decl.ChildCount()); i++ {
		c := decl.Child(i)
		if c != nil && (c.Type() == "statement_block" || c.Type() == "block") {
			return c
		}
	}
	return nil
}

func (e *TypeScriptExtractor) emitArrow(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seenIDs map[string]bool) string {
	name := m.Captures["arrow.name"].Text
	def := m.Captures["arrow.def"]
	id, ok := disambiguateID(seenIDs, filePath+"::"+name, def.StartLine+1)
	if !ok {
		return ""
	}
	meta := map[string]any{"signature": fmt.Sprintf("const %s = () =>", name)}
	docRow, exported := tsDocStartRow(def)
	if doc := ExtractDocAbove(src, docRow, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsTopLevelVisibility(exported)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	// Function-shape (params/returns/generics) on the arrow's body.
	if body := m.Captures["arrow.body"]; body != nil && body.Node != nil {
		emitTSFunctionShape(id, body.Node, src, filePath, def.StartLine+1, result)
		emitJSXRenderEdges(id, body.Node, src, filePath, result)
	}
	return name
}

// emitArrowField handles the `pair → property_identifier → arrow_function`
// shape — `export const api = { health: async () => ... }`. Without
// this, calls inside the arrow body have no enclosing function for
// findEnclosingFunc to attribute them to, so EdgeCalls is silently
// dropped and downstream features (HTTP wrapper inlining, find_usages,
// etc.) lose every endpoint method.
//
// Naming: when the enclosing object is the value of a top-level
// `const owner = { ... }`, we qualify the function name as
// "owner.property" (e.g. "api.health"). Otherwise (inline object as
// argument or return value) we fall back to the bare property name.
// The graph ID always includes the start line so two same-named
// fields in different objects in the same file don't collide.
func (e *TypeScriptExtractor) emitArrowField(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) (ownerName, member, nodeID string) {
	prop := m.Captures["objfn.name"].Text
	def := m.Captures["objfn.def"]
	if prop == "" || def.Node == nil {
		return "", "", ""
	}
	// Walk up: pair → object → ... look for the nearest variable_declarator
	// or assignment whose name we can borrow.
	owner := tsArrowFieldOwner(def.Node, src)
	storeFactory := ""
	if owner == "" || jsIsStoreOptionKey(owner) {
		if b, _, ok := jsStoreFactoryBinding(def.Node, src); ok {
			owner, storeFactory = b, b
		}
	}
	name := prop
	if owner != "" {
		name = owner + "." + prop
	}
	// Disambiguate same-name fields in different objects within one
	// file by suffixing the start line. Cheap, deterministic, keeps
	// the human-readable name visible as Node.Name.
	id := fmt.Sprintf("%s::%s@%d", filePath, name, def.StartLine+1)
	meta := map[string]any{"signature": fmt.Sprintf("%s: () =>", name)}
	if storeFactory != "" {
		meta["store_factory"] = storeFactory
		meta["store_member"] = prop
	}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	// Function shape on the arrow body — covers NestJS controller
	// patterns (`@Controller class Foo { @Get() health = async () => …`)
	// and bare `export const api = { health: async (req) => ... }`
	// shapes whose params/returns/generics weren't surfaced before.
	if body := m.Captures["objfn.body"]; body != nil && body.Node != nil {
		emitTSFunctionShape(id, body.Node, src, filePath, def.StartLine+1, result)
		emitJSXRenderEdges(id, body.Node, src, filePath, result)
	} else {
		emitTSFunctionShape(id, def.Node, src, filePath, def.StartLine+1, result)
	}
	if owner == "" {
		return "", "", ""
	}
	return owner, prop, id
}

// tsArrowFieldOwner walks from a `pair` node up the AST looking for
// the most useful enclosing name to qualify the property with. Returns
// "" when no such name is reachable (e.g. an inline object passed as
// an argument). Stops as soon as it hits a program / class / function
// boundary that wouldn't usefully contribute a name.
func tsArrowFieldOwner(pair *sitter.Node, src []byte) string {
	if pair == nil {
		return ""
	}
	cur := pair.Parent()
	for cur != nil {
		switch cur.Type() {
		case "variable_declarator":
			// const owner = { ... }  →  owner is the first named child.
			if name := cur.ChildByFieldName("name"); name != nil && name.Type() == "identifier" {
				return name.Content(src)
			}
			return ""
		case "assignment_expression":
			// owner = { ... }
			if left := cur.ChildByFieldName("left"); left != nil && left.Type() == "identifier" {
				return left.Content(src)
			}
			return ""
		case "pair":
			// Nested object: walk further out, but use the immediate
			// key as the owner so nested fields stay disambiguated.
			if k := cur.ChildByFieldName("key"); k != nil && k.Type() == "property_identifier" {
				return k.Content(src)
			}
		case "program", "class_body", "function_declaration",
			"method_definition", "arrow_function", "function_expression":
			return ""
		}
		cur = cur.Parent()
	}
	return ""
}

// emitClass writes the class node + Defines edge and runs the
// shallow @Module(...) decorator scan. The deeper per-class walk
// (constructor / fields / static factories) is deferred to the
// post-pass walkClassMembers loop so all three concerns can share
// one walkNodes traversal.
func (e *TypeScriptExtractor) emitClass(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) string {
	name := m.Captures["class.name"].Text
	def := m.Captures["class.def"]
	id := filePath + "::" + name
	meta := map[string]any{}
	docRow, exported := tsDocStartRow(def)
	if doc := ExtractDocAbove(src, docRow, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsTopLevelVisibility(exported)
	if tp := tsTypeParams(def.Node, src); len(tp) > 0 {
		meta["type_params"] = tp
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	if def.Node != nil {
		// @Module(...) lives on the class's direct decorator children
		// (a shallow scan, not a walkNodes), so handling it inline
		// keeps the @Module Provides edges grouped with the class node
		// they originate from. @Inject consumer edges and dynamic-
		// module factory providers are dispatched from walkClassMembers
		// in the post-pass.
		emitModuleBindings(def.Node, src, id, filePath, result)
		emitTSClassHeritage(def.Node, src, filePath, id, result)
		// TypeORM model attribution: @Entity decorator → EdgeModelsTable.
		detectTypeScriptORMModel(def.Node, src, id, name, filePath, result)
		// Generic <T extends Y> on the class declaration.
		emitTSGenericParamNodes(id, def.Node, src, filePath, def.StartLine+1, result)
	}
	return id
}

func (e *TypeScriptExtractor) emitInterface(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	name := m.Captures["iface.name"].Text
	def := m.Captures["iface.def"]
	id := filePath + "::" + name
	var methods []string
	if def.Node != nil {
		methods = extractTSInterfaceMethods(def.Node, src)
	}
	meta := map[string]any{"methods": methods}
	docRow, exported := tsDocStartRow(def)
	if doc := ExtractDocAbove(src, docRow, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsTopLevelVisibility(exported)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindInterface, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	if def.Node != nil {
		emitTSInterfaceHeritage(def.Node, src, filePath, id, result)
		emitTSInterfaceMemberTypeRefs(def.Node, src, id, filePath, result)
	}
}

// emitTSInterfaceMemberTypeRefs emits a type-reference edge from an interface to
// every named type used as a property type or method return type — so the
// types an interface depends on are traversable (a contract's dependency
// surface), which name-only member extraction misses.
func emitTSInterfaceMemberTypeRefs(ifaceNode *sitter.Node, src []byte, ifaceID, filePath string, result *basetypes.ExtractionResult) {
	var body *sitter.Node
	for i := 0; i < int(ifaceNode.NamedChildCount()); i++ {
		c := ifaceNode.NamedChild(i)
		if c.Type() == "interface_body" || c.Type() == "object_type" {
			body = c
			break
		}
	}
	if body == nil {
		return
	}
	seen := map[string]bool{}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		member := body.NamedChild(i)
		ctx := ""
		switch member.Type() {
		case "property_signature":
			ctx = "field"
		case "method_signature":
			ctx = "return_type"
		default:
			continue
		}
		line := int(member.StartPoint().Row) + 1
		// Only the member's OWN type_annotation (property type / return type) —
		// parameter types live inside formal_parameters, a separate child.
		for j := 0; j < int(member.NamedChildCount()); j++ {
			ta := member.NamedChild(j)
			if ta.Type() != "type_annotation" {
				continue
			}
			walkNodes(ta, func(n *sitter.Node) {
				if n.Type() != "type_identifier" {
					return
				}
				tname := n.Content(src)
				if tname == "" || seen[tname] {
					return
				}
				seen[tname] = true
				result.Edges = append(result.Edges, &basetypes.Edge{
					From: ifaceID, To: "unresolved::" + tname, Kind: basetypes.EdgeReferences,
					FilePath: filePath, Line: line, Meta: map[string]any{"ref_context": ctx},
				})
			})
		}
	}
}

// tsCtorTypeName returns the constructed type name from a new_expression's
// constructor node (bare identifier, `ns.Foo` member access, or `Foo<T>`).
func tsCtorTypeName(ctor *sitter.Node, src []byte) string {
	switch ctor.Type() {
	case "identifier", "type_identifier":
		return ctor.Content(src)
	case "member_expression":
		if p := ctor.ChildByFieldName("property"); p != nil {
			return p.Content(src)
		}
	case "generic_type":
		for i := 0; i < int(ctor.NamedChildCount()); i++ {
			c := ctor.NamedChild(i)
			if t := c.Type(); t == "type_identifier" || t == "identifier" {
				return c.Content(src)
			}
		}
	}
	return ""
}

func (e *TypeScriptExtractor) emitTypeAlias(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	name := m.Captures["type.name"].Text
	def := m.Captures["type.def"]
	id := filePath + "::" + name
	meta := map[string]any{}
	docRow, exported := tsDocStartRow(def)
	if doc := ExtractDocAbove(src, docRow, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsTopLevelVisibility(exported)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
}

func (e *TypeScriptExtractor) emitEnum(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	name := m.Captures["enum.name"].Text
	def := m.Captures["enum.def"]
	id := filePath + "::" + name

	meta := map[string]any{"kind": "enum"}
	docRow, exported := tsDocStartRow(def)
	if doc := ExtractDocAbove(src, docRow, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsTopLevelVisibility(exported)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})

	if def.Node == nil {
		return
	}
	// Walk the enum body for member names. The grammar yields enum_body
	// → (property_identifier | enum_assignment) children; handle both.
	for i := 0; i < int(def.Node.ChildCount()); i++ {
		child := def.Node.Child(i)
		if child == nil || child.Type() != "enum_body" {
			continue
		}
		for j := 0; j < int(child.ChildCount()); j++ {
			mem := child.Child(j)
			if mem == nil {
				continue
			}
			var memberName string
			var memberNode *sitter.Node
			switch mem.Type() {
			case "property_identifier":
				memberName = mem.Content(src)
				memberNode = mem
			case "enum_assignment":
				nameNode := mem.ChildByFieldName("name")
				if nameNode != nil {
					memberName = nameNode.Content(src)
					memberNode = mem
				}
			}
			if memberName == "" || memberNode == nil {
				continue
			}
			memberID := id + "." + memberName
			result.Nodes = append(result.Nodes, &basetypes.Node{
				ID: memberID, Kind: basetypes.KindVariable, Name: memberName,
				FilePath:  filePath,
				StartLine: int(memberNode.StartPoint().Row) + 1,
				EndLine:   int(memberNode.EndPoint().Row) + 1,
				Language:  "typescript",
				Meta:      map[string]any{"receiver": name, "kind": "enum_member"},
			})
			result.Edges = append(result.Edges, &basetypes.Edge{
				From: memberID, To: id, Kind: basetypes.EdgeMemberOf,
				FilePath: filePath, Line: int(memberNode.StartPoint().Row) + 1,
			})
		}
	}
}

// emitImport records the import edge and, for default/namespace imports,
// populates the alias→path map used when classifying member-call
// receivers against imported modules.
//
// Named imports are intentionally skipped — `a(x)` is already a plain
// call matched by the call-expression pattern and doesn't go through
// the selector-call path.
func (e *TypeScriptExtractor) emitImport(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, imports map[string]string) {
	path := m.Captures["import.path"]
	importPath := strings.Trim(path.Text, `"'`)
	line := path.StartLine + 1

	// Per-import node: one per `import` statement, deduped by path
	// within a file. Lets find_usages on an import path return the
	// importing files in one hop.
	importNodeID := filePath + "::import::" + importPath
	importMeta := map[string]any{
		"path":        importPath,
		"is_external": isExternalTSImport(importPath),
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID:        importNodeID,
		Kind:      basetypes.KindImport,
		Name:      tsImportDisplayName(importPath),
		FilePath:  filePath,
		StartLine: line,
		EndLine:   line,
		Language:  "typescript",
		Meta:      importMeta,
	})
	// File → import-node uses EdgeContains (the file contains the
	// import statement; it doesn't define the imported module). The
	// resolver-facing file → unresolved::import path stays on
	// EdgeImports unchanged — that's a file-to-file dependency, a
	// different relationship.
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: importNodeID,
		Kind: basetypes.EdgeContains, FilePath: filePath, Line: line,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: "unresolved::import::" + importPath,
		Kind: basetypes.EdgeImports, FilePath: filePath, Line: line,
	})
	defCap, ok := m.Captures["import.def"]
	if !ok || defCap.Node == nil {
		return
	}
	// Per-binding edges (`import { a, b as c }`) on top of the module edge.
	emitJSPerBindingImports(defCap.Node, importPath, fileID, filePath, src, result)
	for i := 0; i < int(defCap.Node.NamedChildCount()); i++ {
		child := defCap.Node.NamedChild(i)
		if child.Type() != "import_clause" {
			continue
		}
		for j := 0; j < int(child.NamedChildCount()); j++ {
			c := child.NamedChild(j)
			switch c.Type() {
			case "identifier": // default: `import Foo from ...`
				imports[c.Content(src)] = importPath
			case "namespace_import": // `import * as Foo from ...`
				for k := 0; k < int(c.NamedChildCount()); k++ {
					if id := c.NamedChild(k); id.Type() == "identifier" {
						imports[id.Content(src)] = importPath
					}
				}
			}
		}
	}
}

// emitReExport records the alias-aware re-export edges for an
// `export ... from "mod"` statement (the barrel-file forwarding form).
func (e *TypeScriptExtractor) emitReExport(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult) {
	def, ok := m.Captures["reexport.def"]
	if !ok || def.Node == nil {
		return
	}
	importPath := strings.Trim(m.Captures["reexport.path"].Text, `"'`+"`")
	emitJSReExport(def.Node, importPath, fileID, filePath, src, result)
}

// emitMethod is called once per method_definition captured at root
// scope. The enclosing class is found by walking up the parent chain
// to the nearest class_declaration. Method shorthand inside an object
// literal — `const api = { process() {...} }` — also parses as a
// `method_definition` (its container is an `object`, not a
// `class_declaration`); those are routed to emitObjectLiteralMethod so
// they get a real KindFunction node instead of being silently dropped.
// The returned (owner, member, id) triple is non-empty only for an
// object-literal shorthand and lets Extract register the member so a
// later `owner.method()` call resolves to it directly.
func (e *TypeScriptExtractor) emitMethod(m prequery.QueryResult, filePath string, src []byte, result *basetypes.ExtractionResult, annotationSeen map[string]bool, seenIDs map[string]bool) (owner, member, id string) {
	def := m.Captures["method.def"]
	if def.Node == nil {
		return "", "", ""
	}
	classNode := findEnclosingClass(def.Node)
	if classNode == nil {
		return e.emitObjectLiteralMethod(m, filePath, src, result)
	}
	classNameNode := classNode.ChildByFieldName("name")
	if classNameNode == nil {
		return "", "", ""
	}
	className := classNameNode.Content(src)
	classID := filePath + "::" + className
	name := m.Captures["method.name"].Text
	methodID, methodOK := disambiguateID(seenIDs, classID+"."+name, def.StartLine+1)
	if !methodOK {
		return "", "", ""
	}
	node := &basetypes.Node{
		ID: methodID, Kind: basetypes.KindMethod, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     map[string]any{"receiver": className},
	}
	if rt := extractTSMethodReturnType(def.Node, src); rt != "" {
		node.Meta["return_type"] = rt
	}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		node.Meta["doc"] = doc
	}
	node.Meta["visibility"] = tsMemberVisibility(def.Node, src)
	if body := tsFunctionBody(def.Node); body != nil {
		StampFunctionMetrics(node, body, "typescript")
	}
	result.Nodes = append(result.Nodes, node)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: methodID, To: classID, Kind: basetypes.EdgeMemberOf,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	// Function shape (params, return type, generics) for the method.
	emitTSFunctionShape(methodID, def.Node, src, filePath, def.StartLine+1, result)
	// JSX child rendering inside the method body (covers React class
	// components' render() methods).
	if body := tsFunctionBody(def.Node); body != nil {
		emitJSXRenderEdges(methodID, body, src, filePath, result)
	}
	// NestJS-style dispatch decorators (@UseGuards/@UseInterceptors/...)
	// are SIBLINGS of method_definition inside class_body — walk backward.
	// Each decorator also produces an EdgeAnnotated → annotation node so
	// agents can query "find all @<X>" without re-deriving the dispatch
	// rules every time.
	for sib := def.Node.PrevSibling(); sib != nil && sib.Type() == "decorator"; sib = sib.PrevSibling() {
		emitDispatchFromDecorator(sib, src, methodID, filePath, result)
		emitTSAnnotationEdges([]*sitter.Node{sib}, methodID, filePath, src, result, annotationSeen)
	}
	return "", "", ""
}

// emitObjectLiteralMethod handles method shorthand inside an object
// literal — `export const api = { process() {...} }`. tree-sitter
// parses `process()` as a `method_definition` whose container is an
// `object`, so emitMethod's class walk finds nothing; without this the
// shorthand method has no graph node at all and a call `api.process()`
// either resolves to nothing or — worse — to an unrelated free
// `process` function elsewhere in the repo.
//
// The node is named `<owner>.<method>` (e.g. `api.process`), matching
// emitArrowField's owner-qualified convention, and its ID carries the
// start line so two same-named shorthand methods in one file don't
// collide. Returns (owner, member, id) when the owner is a top-level
// `const owner = { ... }` binding so Extract can register the member
// for direct call resolution; returns empty strings for an inline /
// anonymous object whose calls can't be attributed to an owner name.
func (e *TypeScriptExtractor) emitObjectLiteralMethod(m prequery.QueryResult, filePath string, src []byte, result *basetypes.ExtractionResult) (owner, member, id string) {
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
	owner = tsArrowFieldOwner(def.Node, src)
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
	meta := map[string]any{"signature": fmt.Sprintf("%s()", name)}
	if storeFactory != "" {
		meta["store_factory"] = storeFactory
		meta["store_member"] = member
	}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	if rt := extractTSMethodReturnType(def.Node, src); rt != "" {
		meta["return_type"] = rt
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: filePath, To: id, Kind: basetypes.EdgeDefines,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	emitTSFunctionShape(id, def.Node, src, filePath, def.StartLine+1, result)
	if body := tsFunctionBody(def.Node); body != nil {
		emitJSXRenderEdges(id, body, src, filePath, result)
	}
	if owner == "" {
		return "", "", ""
	}
	return owner, member, id
}

func (e *TypeScriptExtractor) emitClassProperty(m prequery.QueryResult, filePath string, src []byte, result *basetypes.ExtractionResult, annotationSeen map[string]bool) {
	def := m.Captures["prop.def"]
	if def.Node == nil {
		return
	}
	classNode := findEnclosingClass(def.Node)
	if classNode == nil {
		return
	}
	classNameNode := classNode.ChildByFieldName("name")
	if classNameNode == nil {
		return
	}
	className := classNameNode.Content(src)
	classID := filePath + "::" + className
	name := m.Captures["prop.name"].Text
	id := classID + "." + name
	meta := map[string]any{"receiver": className, "kind": "class_property"}
	if doc := ExtractDocAbove(src, def.StartLine, DocLangBlockStar); doc != "" {
		meta["doc"] = doc
	}
	meta["visibility"] = tsMemberVisibility(def.Node, src)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindVariable, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "typescript",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: id, To: classID, Kind: basetypes.EdgeMemberOf,
		FilePath: filePath, Line: def.StartLine + 1,
	})
	// Decorators on a class field can appear two ways depending on
	// grammar version: as previous siblings in the class body, or as
	// direct children of the public_field_definition node. Try both
	// locations.
	for sib := def.Node.PrevSibling(); sib != nil && sib.Type() == "decorator"; sib = sib.PrevSibling() {
		emitTSAnnotationEdges([]*sitter.Node{sib}, id, filePath, src, result, annotationSeen)
	}
	for i := 0; i < int(def.Node.ChildCount()); i++ {
		c := def.Node.Child(i)
		if c != nil && c.Type() == "decorator" {
			emitTSAnnotationEdges([]*sitter.Node{c}, id, filePath, src, result, annotationSeen)
		}
	}
}

// findEnclosingClass walks up the parent chain looking for the nearest
// class_declaration ancestor. Returns nil when the node is not inside
// a class.
func findEnclosingClass(n *sitter.Node) *sitter.Node {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Type() == "class_declaration" {
			return p
		}
	}
	return nil
}
