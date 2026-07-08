package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/javascript"
)

// qJSAll is a single tree-sitter query alternating over every pattern
// the JavaScript extractor needs. One tree walk per file replaces the
// 9+ `parser.RunQuery` calls (counting the per-class jsQMethod re-run).
// Capture names are disjoint across patterns so the dispatch in Extract
// can branch on which name is set. Method-to-class membership uses a
// parent walk on method_definition; the const-arrow-vs-var dedupe is
// handled by emitting arrow first and skipping the var pattern when
// the name is already owned by an arrow.
const qJSAll = `
[
  (function_declaration
    name: (identifier) @func.name) @func.def

  (lexical_declaration
    (variable_declarator
      name: (identifier) @arrow.name
      value: (arrow_function))) @arrow.def

  (class_declaration
    name: (identifier) @class.name) @class.def

  (pair
    key: (property_identifier) @objfn.name
    value: (arrow_function)) @objfn.def

  (method_definition
    name: (property_identifier) @method.name) @method.def

  (field_definition
    property: (property_identifier) @classarrow.name
    value: (arrow_function)) @classarrow.def

  ; Anonymous arrow function as call argument (e.g., Express route callbacks)
  (call_expression
    arguments: (arguments
      (arrow_function) @anon_arrow.def))

  ; Anonymous arrow function in pair value (object property)
  (pair
    key: (property_identifier) @anon_arrow_pair.key
    value: (arrow_function)) @anon_arrow_pair.def

  (import_statement
    source: (string (string_fragment) @import.path)) @import.def

  (export_statement
    source: (string (string_fragment) @reexport.path)) @reexport.def

  (call_expression
    function: (identifier) @req.name
    arguments: (arguments (string (string_fragment) @req.path))) @req.def

  (call_expression
    function: (identifier) @call.name) @call.expr

  (call_expression
    function: (member_expression
      object: (_) @callm.receiver
      property: (property_identifier) @callm.method)) @callm.expr

  (lexical_declaration
    (variable_declarator
      name: (identifier) @var.name)) @var.def

  (variable_declaration
    (variable_declarator
      name: (identifier) @varDecl.name)) @varDecl.def
]
`

// JavaScriptExtractor extracts JavaScript source files.
type JavaScriptExtractor struct {
	lang *sitter.Language
	qAll *prequery.PreparedQuery
}

func NewJavaScriptExtractor() *JavaScriptExtractor {
	lang := javascript.GetLanguage()
	return &JavaScriptExtractor{
		lang: lang,
		qAll: prequery.MustPreparedQuery(qJSAll, lang),
	}
}

func (e *JavaScriptExtractor) Language() string { return "javascript" }
func (e *JavaScriptExtractor) Extensions() []string {
	// .xsjs / .xsjslib are SAP HANA XS server-side JavaScript — plain JS by
	// grammar, so the JS extractor's tree-sitter query mines their (typically
	// IIFE/AMD-wrapped) inner functions the same as any .js module.
	return []string{".js", ".jsx", ".mjs", ".cjs", ".xsjs", ".xsjslib"}
}

// --- Deferred match buffers ----------------------------------------

type jsDeferredCall struct {
	name        string
	receiver    string
	line        int
	isMember    bool
	expr        *sitter.Node
	returnUsage string
}

type jsDeferredVar struct {
	name    string
	defNode *sitter.Node
	line    int
	endLine int
}

func (e *JavaScriptExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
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
		Language: "javascript",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	arrowNames := make(map[string]bool)
	objLiteralMembers := map[string]map[string]string{}
	registerObjMember := func(owner, member, id string) {
		if owner == "" || member == "" || id == "" {
			return
		}
		set := objLiteralMembers[owner]
		if set == nil {
			set = map[string]string{}
			objLiteralMembers[owner] = set
		}
		set[member] = id
	}

	var calls []jsDeferredCall
	var vars []jsDeferredVar
	var importPaths []string
	seenIDs := map[string]bool{}

	prequery.EachMatch(e.qAll, root, src, func(m prequery.QueryResult) {
		switch {
		case m.Captures["func.def"] != nil:
			e.emitFunction(m, filePath, fileID, src, result, seenIDs)
		case m.Captures["arrow.def"] != nil:
			e.emitArrow(m, filePath, fileID, src, result, arrowNames, seenIDs)
		case m.Captures["class.def"] != nil:
			e.emitClass(m, filePath, fileID, src, result)
		case m.Captures["objfn.def"] != nil:
			registerObjMember(e.emitObjectArrowFieldWithCalls(m, filePath, fileID, src, result, &calls))
		case m.Captures["method.def"] != nil:
			registerObjMember(e.emitMethod(m, filePath, fileID, src, result, seenIDs))
		case m.Captures["classarrow.def"] != nil:
			e.emitClassArrowField(m, filePath, fileID, src, result)
		case m.Captures["anon_arrow.def"] != nil:
			e.emitAnonymousArrow(m, filePath, fileID, src, result, seenIDs)
		case m.Captures["anon_arrow_pair.def"] != nil:
			registerObjMember(e.emitAnonymousArrowPair(m, filePath, fileID, src, result, seenIDs))
		case m.Captures["import.def"] != nil:
			e.emitImport(m, filePath, fileID, src, result)
			if p := m.Captures["import.path"]; p != nil {
				importPaths = append(importPaths, p.Text)
			}
		case m.Captures["reexport.def"] != nil:
			e.emitReExport(m, filePath, fileID, src, result)
		case m.Captures["req.def"] != nil:
			e.emitRequire(m, filePath, fileID, result)
			if m.Captures["req.name"] != nil && m.Captures["req.name"].Text == "require" {
				if p := m.Captures["req.path"]; p != nil {
					importPaths = append(importPaths, p.Text)
				}
			}
		case m.Captures["callm.expr"] != nil:
			expr := m.Captures["callm.expr"]
			dc := jsDeferredCall{
				name:        m.Captures["callm.method"].Text,
				line:        expr.StartLine + 1,
				isMember:    true,
				expr:        expr.Node,
				returnUsage: classifyReturnUsage(expr.Node, src, jsTSReturnUsageSpec),
			}
			if r := m.Captures["callm.receiver"]; r != nil {
				dc.receiver = r.Text
			}
			calls = append(calls, dc)
		case m.Captures["call.expr"] != nil:
			expr := m.Captures["call.expr"]
			calls = append(calls, jsDeferredCall{
				name:        m.Captures["call.name"].Text,
				line:        expr.StartLine + 1,
				returnUsage: classifyReturnUsage(expr.Node, src, jsTSReturnUsageSpec),
			})
		case m.Captures["var.def"] != nil:
			def := m.Captures["var.def"]
			vars = append(vars, jsDeferredVar{name: m.Captures["var.name"].Text, defNode: def.Node, line: def.StartLine + 1, endLine: def.EndLine + 1})
		case m.Captures["varDecl.def"] != nil:
			def := m.Captures["varDecl.def"]
			vars = append(vars, jsDeferredVar{name: m.Captures["varDecl.name"].Text, defNode: def.Node, line: def.StartLine + 1, endLine: def.EndLine + 1})
		}
	})

	for _, v := range vars {
		if arrowNames[v.name] {
			continue
		}
		parent := v.defNode.Parent()
		if parent != nil && parent.Type() == "export_statement" {
			parent = parent.Parent()
		}
		if parent == nil || parent.Type() != "program" {
			continue
		}
		id := filePath + "::" + v.name
		result.Nodes = append(result.Nodes, &basetypes.Node{ID: id, Kind: basetypes.KindVariable, Name: v.name, FilePath: filePath, StartLine: v.line, EndLine: v.endLine, Language: "javascript"})
		result.Edges = append(result.Edges, &basetypes.Edge{From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: v.line})
	}

	destructured := map[string]string{}
	for _, dm := range jsDestructureGetStateRE.FindAllStringSubmatch(string(src), -1) {
		binding := dm[2]
		for _, nm := range strings.Split(dm[1], ",") {
			nm = strings.TrimSpace(nm)
			if i := strings.IndexByte(nm, ':'); i >= 0 {
				nm = strings.TrimSpace(nm[i+1:])
			}
			if nm != "" {
				destructured[nm] = binding
			}
		}
	}

	funcRanges := buildFuncRanges(result)
	for _, c := range calls {
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		if c.isMember {
			if members, ok := objLiteralMembers[c.receiver]; ok {
				if memberID, ok := members[c.name]; ok {
					edge := &basetypes.Edge{From: callerID, To: memberID, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Origin: basetypes.OriginASTResolved, Confidence: 0.92}
					stampReturnUsage(edge, c.returnUsage)
					result.Edges = append(result.Edges, edge)
					continue
				}
			}
			if binding, ok := jsParseGetStateChain(c.receiver); ok {
				if memberID := objLiteralMembers[binding][c.name]; memberID != "" {
					edge := &basetypes.Edge{From: callerID, To: memberID, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Origin: basetypes.OriginASTResolved, Confidence: 0.9}
					stampReturnUsage(edge, c.returnUsage)
					result.Edges = append(result.Edges, edge)
					continue
				}
				edge := &basetypes.Edge{From: callerID, To: "unresolved::*." + c.name, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Meta: map[string]any{"via": "store-factory", "store_binding": binding, "store_action": c.name}}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				continue
			}
			edge := &basetypes.Edge{From: callerID, To: "unresolved::*." + c.name, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
			continue
		}
		if binding, ok := destructured[c.name]; ok {
			if memberID := objLiteralMembers[binding][c.name]; memberID != "" {
				edge := &basetypes.Edge{From: callerID, To: memberID, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Origin: basetypes.OriginASTResolved, Confidence: 0.9}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				continue
			}
			edge := &basetypes.Edge{From: callerID, To: "unresolved::" + c.name, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Meta: map[string]any{"via": "store-factory", "store_binding": binding, "store_action": c.name}}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
			continue
		}
		edge := &basetypes.Edge{From: callerID, To: "unresolved::" + c.name, Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line}
		stampReturnUsage(edge, c.returnUsage)
		result.Edges = append(result.Edges, edge)
	}

	var pubsubEvents []pubsubEvent
	for _, c := range calls {
		if !c.isMember || c.expr == nil {
			continue
		}
		if ev, ok := detectJSPubsubCall(c.expr, c.name, src, importPaths, c.line); ok {
			pubsubEvents = append(pubsubEvents, ev)
		}
	}
	pubsubEvents = append(pubsubEvents, detectJSRealtimeEvents(src)...)
	emitPubsubEvents(pubsubEvents, func(line int) string { return findEnclosingFunc(funcRanges, line) }, filePath, "javascript", result)

	emitSQLCallsiteEdges(src, "javascript", func(line int) string { return findEnclosingFunc(funcRanges, line) }, filePath, result)

	rnVars := rnNativeModuleVars(src)
	for _, c := range calls {
		if !c.isMember {
			continue
		}
		module := detectRNNativeModule(c.receiver, rnVars)
		if module == "" {
			continue
		}
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		edge := &basetypes.Edge{From: callerID, To: rnNativePlaceholder(module, c.name), Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Meta: map[string]any{"via": rnNativeVia, "rn_module": module, "rn_method": c.name}}
		stampReturnUsage(edge, c.returnUsage)
		result.Edges = append(result.Edges, edge)
	}

	if runner := DetectJSTSTestRunner(filePath, src, importPaths); runner != "" {
		if fileNode.Meta == nil {
			fileNode.Meta = map[string]any{}
		}
		fileNode.Meta["test_runner"] = runner
	}

	captureValueRefCandidates(result, root, filePath, src)
	captureFnValueCandidates(result, root, filePath, src)

	return result, nil
}
