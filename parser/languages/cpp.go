package languages

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"

	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/cpp"
)

// qCppAll is a single tree-sitter query alternating over every pattern
// the C++ extractor needs. One tree walk per file replaces the 8
// `parser.RunQuery` calls the previous design made (each of which
// recompiled its query and ran an independent cursor over the whole
// tree). Capture names are disjoint across patterns so the dispatch
// in Extract can branch on which name is set. Class-method extraction
// still walks the class_specifier body inline — C++ methods can have
// declarators other than bare identifiers (destructor_name,
// field_identifier, qualified_identifier), which the legacy code
// handled via extractFuncName and an explicit body walk; keeping that
// walk inside the class.def dispatch preserves behaviour while still
// collapsing the repeated whole-tree scans into one.
const qCppAll = `
[
  (namespace_definition
    name: (namespace_identifier) @ns.name) @ns.def

  (class_specifier
    name: (type_identifier) @class.name) @class.def

  (struct_specifier
    name: (type_identifier) @struct.name) @struct.def

  (enum_specifier
    name: (type_identifier) @enum.name) @enum.def

  (function_definition
    declarator: (function_declarator
      declarator: (identifier) @func.name)) @func.def

  (function_definition
    declarator: (function_declarator
      declarator: (qualified_identifier
        name: (identifier) @qfunc.name))) @qfunc.def

  (preproc_include
    path: (_) @include.path) @include.def

  (preproc_def
    name: (identifier) @macro.name) @macro.def

  (preproc_function_def
    name: (identifier) @macrofn.name) @macrofn.def

  (call_expression
    function: (identifier) @call.name) @call.expr

  (call_expression
    function: (field_expression
      field: (field_identifier) @callm.method)) @callm.expr
]
`

// CppExtractor extracts C++ source files into graph nodes and edges.
type CppExtractor struct {
	lang *sitter.Language
	qAll *prequery.PreparedQuery
}

func NewCppExtractor() *CppExtractor {
	lang := cpp.GetLanguage()
	return &CppExtractor{
		lang: lang,
		qAll: prequery.MustPreparedQuery(qCppAll, lang),
	}
}

func (e *CppExtractor) Language() string { return "cpp" }
func (e *CppExtractor) Extensions() []string {
	return []string{".cpp", ".cc", ".cxx", ".hpp", ".hxx"}
}

// --- Deferred call buffer ----------------------------------------

// cppDeferredCall buffers a call site discovered during the
// per-match walk so the post-pass can attribute it to the enclosing
// function once funcRanges is built. argTypes carries the C++ ADL
// hint set populated by extractCppCallArgTypes.
type cppDeferredCall struct {
	name     string
	line     int
	isMember bool
	argTypes []string
}

func (e *CppExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	tree, err := prequery.ParseFile(src, e.lang)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: int(root.EndPoint().Row) + 1,
		Language: "cpp",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)
	var calls []cppDeferredCall

	prequery.EachMatch(e.qAll, root, src, func(m prequery.QueryResult) {
		switch {

		case m.Captures["ns.def"] != nil:
			e.emitNamespace(m, filePath, fileID, result)

		case m.Captures["class.def"] != nil:
			e.emitClass(m, filePath, fileID, src, result, seen)

		case m.Captures["struct.def"] != nil:
			e.emitStruct(m, filePath, fileID, result, seen)

		case m.Captures["enum.def"] != nil:
			e.emitEnum(m, filePath, fileID, result, seen)

		case m.Captures["func.def"] != nil:
			// Check if this is an out-of-line class method (qualified_identifier)
			if e.isCppClassMethod(m, src) {
				e.emitClassMethod(m, filePath, fileID, src, result, seen)
			} else {
				e.emitFunction(m, filePath, fileID, src, result, seen)
			}

		case m.Captures["qfunc.def"] != nil:
			// Qualified function definition (class method)
			e.emitClassMethod(m, filePath, fileID, src, result, seen)

		case m.Captures["include.def"] != nil:
			e.emitInclude(m, filePath, fileID, result)

		case m.Captures["macro.def"] != nil:
			emitCMacro(m.Captures["macro.def"].Node, false, filePath, fileID, "cpp", src, result, seen)

		case m.Captures["macrofn.def"] != nil:
			emitCMacro(m.Captures["macrofn.def"].Node, true, filePath, fileID, "cpp", src, result, seen)

		case m.Captures["callm.expr"] != nil:
			expr := m.Captures["callm.expr"]
			calls = append(calls, cppDeferredCall{
				name:     m.Captures["callm.method"].Text,
				line:     expr.StartLine + 1,
				isMember: true,
				argTypes: extractCppCallArgTypes(expr.Node, src),
			})

		case m.Captures["call.expr"] != nil:
			expr := m.Captures["call.expr"]
			calls = append(calls, cppDeferredCall{
				name:     m.Captures["call.name"].Text,
				line:     expr.StartLine + 1,
				argTypes: extractCppCallArgTypes(expr.Node, src),
			})
		}
	})

	// Resolve call edges against funcRanges.
	funcRanges := buildFuncRanges(result)
	for _, c := range calls {
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		edge := &basetypes.Edge{
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			From: callerID,
		}
		if c.isMember {
			edge.To = "unresolved::*." + c.name
		} else {
			edge.To = "unresolved::" + c.name
		}
		if len(c.argTypes) > 0 {
			edge.Meta = map[string]any{
				"scope_arg_types": strings.Join(c.argTypes, ","),
			}
		}
		result.Edges = append(result.Edges, edge)
	}

	return result, nil
}

// --- Per-match emit helpers -----------------------------------------

func (e *CppExtractor) emitNamespace(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult) {
	name := m.Captures["ns.name"].Text
	def := m.Captures["ns.def"]
	id := filePath + "::" + name
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindPackage, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "cpp",
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
}

// emitClass emits the class node and walks its body inline for methods.
// The inline body walk replaces legacy extractClassMethods and catches
// declarators the outer function_definition query misses
// (field_identifier, destructor_name, qualified_identifier).
func (e *CppExtractor) emitClass(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	className := m.Captures["class.name"].Text
	def := m.Captures["class.def"]
	classID := filePath + "::" + className
	if seen[classID] {
		return
	}
	seen[classID] = true
	meta := map[string]any{}
	if ns := enclosingCppNamespace(def.Node, src); ns != "" {
		meta["scope_ns"] = ns
	}
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: classID, Kind: basetypes.KindType, Name: className,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "cpp", Meta: meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: classID, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
	// Extract extends/implements edges for all base classes
	e.extractCppInheritance(def.Node, src, filePath, classID, result)
	e.walkClassBody(def.Node, src, filePath, fileID, className, classID, seen, result)
}

func (e *CppExtractor) walkClassBody(classNode *sitter.Node, src []byte, filePath, fileID, className, classID string, seen map[string]bool, result *basetypes.ExtractionResult) {
	var body *sitter.Node
	for i := 0; i < int(classNode.NamedChildCount()); i++ {
		child := classNode.NamedChild(i)
		if child.Type() == "field_declaration_list" {
			body = child
			break
		}
	}
	if body == nil {
		return
	}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		child := body.NamedChild(i)
		switch child.Type() {
		case "access_specifier":
			continue
		case "function_definition":
			e.addMethodFromNode(child, src, filePath, fileID, className, classID, seen, result)
		case "declaration_list":
			for j := 0; j < int(child.NamedChildCount()); j++ {
				gc := child.NamedChild(j)
				if gc.Type() == "function_definition" {
					e.addMethodFromNode(gc, src, filePath, fileID, className, classID, seen, result)
				}
			}
		}
	}
}

func (e *CppExtractor) addMethodFromNode(funcNode *sitter.Node, src []byte, filePath, fileID, className, classID string, seen map[string]bool, result *basetypes.ExtractionResult) {
	methodName := extractFuncName(funcNode, src)
	if methodName == "" {
		return
	}
	startLine := int(funcNode.StartPoint().Row) + 1
	endLine := int(funcNode.EndPoint().Row) + 1

	id := filePath + "::" + className + "." + methodName
	if seen[id] {
		id = filePath + "::" + className + "." + methodName + "_L" + fmt.Sprint(startLine)
	}
	if seen[id] {
		return
	}
	seen[id] = true
	// Mark line so the function_definition dispatcher skips this.
	seen[filePath+"::_method_L"+fmt.Sprint(startLine)] = true

	meta := map[string]any{"receiver": className, "scope_class": className}
	if ns := enclosingCppNamespace(funcNode, src); ns != "" {
		meta["scope_ns"] = ns
	}
	if rt := cppReturnType(funcNode, src); rt != "" {
		meta["return_type"] = rt
	}
	stampCppSignature(meta, funcNode, src)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindMethod, Name: methodName,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "cpp",
		Meta:     meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: id, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine,
	})
	// 提取方法参数
	e.extractParameters(funcNode, src, filePath, fileID, id, result)
}

// cppReturnType returns the base return type of a C++ function/method node (its
// `type` field), stripping reference/pointer/const/template decoration to the
// bare type name — the seed for chained-factory receiver inference
// (`Foo::make().x()`).
func cppReturnType(node *sitter.Node, src []byte) string {
	t := node.ChildByFieldName("type")
	if t == nil {
		return ""
	}
	rt := strings.TrimSpace(t.Content(src))
	rt = strings.TrimPrefix(rt, "const ")
	rt = strings.TrimRight(rt, " &*")
	if i := strings.IndexByte(rt, '<'); i >= 0 {
		rt = strings.TrimSpace(rt[:i])
	}
	return rt
}

func (e *CppExtractor) emitStruct(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult, seen map[string]bool) {
	name := m.Captures["struct.name"].Text
	def := m.Captures["struct.def"]
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "cpp",
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
}

func (e *CppExtractor) emitEnum(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult, seen map[string]bool) {
	name := m.Captures["enum.name"].Text
	def := m.Captures["enum.def"]
	id := filePath + "::" + name
	if seen[id] {
		return
	}
	seen[id] = true
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindType, Name: name,
		FilePath: filePath, StartLine: def.StartLine + 1, EndLine: def.EndLine + 1,
		Language: "cpp",
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: def.StartLine + 1,
	})
}

// emitClassMethod emits an out-of-line class method (qualified_identifier)
// e.g., "std::string VulnParent::executeCommand(const std::string& cmd)"
func (e *CppExtractor) emitClassMethod(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	// Support both capture names: func.def and qfunc.def
	funcDef := m.Captures["func.def"]
	if funcDef == nil {
		funcDef = m.Captures["qfunc.def"]
	}
	if funcDef == nil {
		return
	}

	methodName := extractFuncName(funcDef.Node, src)
	if methodName == "" {
		return
	}

	startLine := int(funcDef.StartLine) + 1
	endLine := int(funcDef.EndLine) + 1

	// Extract class name from qualified_identifier
	className := extractCppClassName(funcDef.Node, src)
	if className == "" {
		// Fallback: treat as regular function
		e.emitFunction(m, filePath, fileID, src, result, seen)
		return
	}

	// Build classID: try to find corresponding .h file using rootPath
	// The class is declared in .h, so classID uses .h path
	classID := "unresolved::" + className
	// Method is implemented in .cpp, so methodID uses .cpp path
	methodID := filePath + "::" + className + "." + methodName

	if seen[methodID] {
		return
	}
	seen[methodID] = true

	// Emit method node
	meta := map[string]any{"receiver": className, "scope_class": className, "inline": false}
	if ns := enclosingCppNamespace(funcDef.Node, src); ns != "" {
		meta["scope_ns"] = ns
	}
	if rt := cppReturnType(funcDef.Node, src); rt != "" {
		meta["return_type"] = rt
	}
	stampCppSignature(meta, funcDef.Node, src)

	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: methodID, Kind: basetypes.KindMethod, Name: methodName,
		FilePath: filePath, StartLine: startLine, EndLine: endLine,
		Language: "cpp", Meta: meta,
	})

	// Emit edges
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: methodID, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: methodID, To: classID, Kind: basetypes.EdgeMemberOf, FilePath: filePath, Line: startLine,
	})
}

// extractCppClassName extracts the class name from a qualified_identifier
func extractCppClassName(funcNode *sitter.Node, src []byte) string {
	for i := 0; i < int(funcNode.NamedChildCount()); i++ {
		child := funcNode.NamedChild(i)
		if child.Type() == "function_declarator" {
			for j := 0; j < int(child.NamedChildCount()); j++ {
				gc := child.NamedChild(j)
				if gc.Type() == "qualified_identifier" {
					// Get the scope (class name) from qualified_identifier
					for k := 0; k < int(gc.NamedChildCount()); k++ {
						gchild := gc.NamedChild(k)
						if gchild.Type() == "namespace_identifier" || gchild.Type() == "type_identifier" {
							return gchild.Content(src)
						}
					}
				}
			}
		}
	}
	return ""
}

// emitFunction emits a free function. When the same line was already
// claimed by the class-body walk (seen "_method_L<line>"), this is a
// class method with a bare identifier declarator that was emitted
// through addMethodFromNode — skip the duplicate.
func (e *CppExtractor) emitFunction(m prequery.QueryResult, filePath, fileID string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	name := m.Captures["func.name"].Text
	def := m.Captures["func.def"]
	startLine := def.StartLine + 1
	lineKey := filePath + "::_method_L" + fmt.Sprint(startLine)
	if seen[lineKey] {
		return
	}
	id := filePath + "::" + name
	if seen[id] {
		id = filePath + "::" + name + "_L" + fmt.Sprint(startLine)
	}
	if seen[id] {
		return
	}
	seen[id] = true
	meta := map[string]any{}
	if ns := enclosingCppNamespace(def.Node, src); ns != "" {
		meta["scope_ns"] = ns
	}
	stampCppSignature(meta, def.Node, src)
	result.Nodes = append(result.Nodes, &basetypes.Node{
		ID: id, Kind: basetypes.KindFunction, Name: name,
		FilePath: filePath, StartLine: startLine, EndLine: def.EndLine + 1,
		Language: "cpp", Meta: meta,
	})
	result.Edges = append(result.Edges, &basetypes.Edge{
		From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: startLine,
	})
	// 提取函数参数
	e.extractParameters(def.Node, src, filePath, fileID, id, result)
}

func (e *CppExtractor) emitInclude(m prequery.QueryResult, filePath, fileID string, result *basetypes.ExtractionResult) {
	pathCap := m.Captures["include.path"]
	raw := strings.TrimSpace(pathCap.Text)
	kind := "system"
	if strings.HasPrefix(raw, `"`) {
		kind = "quoted"
	}
	includePath := strings.Trim(raw, `"<>`)
	result.Edges = append(result.Edges, &basetypes.Edge{
		From:     fileID,
		To:       "unresolved::import::" + includePath,
		Kind:     basetypes.EdgeImports,
		FilePath: filePath,
		Line:     pathCap.StartLine + 1,
		Meta:     map[string]any{"include_kind": kind},
	})
}
