package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/tsx"
	"github.com/winezer0/codeindex/parser/tsitter/typescript"
)

// tsQAll is one tree-sitter query with 13 alternation patterns covering
// everything the TypeScript extractor needs at the root of a file. One
// query = one tree walk per Extract call, down from 14 walks in the
// per-query-per-call design. Each pattern uses a disjoint set of
// capture names so the dispatch below can branch on which name is set.
//
// method_definition and public_field_definition are captured at file
// scope here (hoisted out of per-class subqueries); the dispatcher
// walks up from the matched node to find the enclosing class.
const tsQAll = `
[
  (function_declaration
    name: (identifier) @func.name) @func.def

  (lexical_declaration
    (variable_declarator
      name: (identifier) @arrow.name
      value: (arrow_function) @arrow.body)) @arrow.def

  (pair
    key: (property_identifier) @objfn.name
    value: (arrow_function) @objfn.body) @objfn.def

  (class_declaration
    name: (type_identifier) @class.name) @class.def

  (interface_declaration
    name: (type_identifier) @iface.name) @iface.def

  (type_alias_declaration
    name: (type_identifier) @type.name) @type.def

  (enum_declaration
    name: (identifier) @enum.name) @enum.def

  (import_statement
    source: (string) @import.path) @import.def

  (export_statement
    source: (string) @reexport.path) @reexport.def

  (call_expression
    function: (identifier) @call.name) @call.expr

  (call_expression
    function: (member_expression
      object: (_) @callm.receiver
      property: (property_identifier) @callm.method)) @callm.expr

  (lexical_declaration
    (variable_declarator
      name: (identifier) @tvar.name
      type: (type_annotation (_) @tvar.type))) @tvar.def

  (lexical_declaration
    (variable_declarator
      name: (identifier) @var.name)) @var.def

  (method_definition
    name: (property_identifier) @method.name) @method.def

  (public_field_definition
    name: (property_identifier) @prop.name) @prop.def
]
`

// TypeScriptExtractor extracts TypeScript/JavaScript source files.
//
// Two grammars share one extractor: the plain `typescript` grammar
// (used for .ts) and the `tsx` grammar (used for .tsx). Both expose
// the same node types for the patterns this extractor cares about
// (function_declaration / method_definition / class_declaration /
// arrow_function / etc.); TSX additionally exposes JSX nodes
// (jsx_element, jsx_self_closing_element) that the EdgeRendersChild
// walker matches against. We can't merge into one grammar because
// TS and TSX disagree on `<T>x` (TSX treats it as a JSX opening element,
// TS as a type assertion); per-extension dispatch keeps both honest.
type TypeScriptExtractor struct {
	lang    *sitter.Language
	qAll    *prequery.PreparedQuery
	tsxLang *sitter.Language
	tsxQAll *prequery.PreparedQuery
}

func NewTypeScriptExtractor() *TypeScriptExtractor {
	lang := typescript.GetLanguage()
	tsxLang := tsx.GetLanguage()
	return &TypeScriptExtractor{
		lang:    lang,
		qAll:    prequery.MustPreparedQuery(tsQAll, lang),
		tsxLang: tsxLang,
		tsxQAll: prequery.MustPreparedQuery(tsQAll, tsxLang),
	}
}

func (e *TypeScriptExtractor) Language() string { return "typescript" }

// .mts (ES module TS) and .cts (CommonJS TS) parse with the plain TS
// grammar; grammarFor only selects TSX for the .tsx suffix.
func (e *TypeScriptExtractor) Extensions() []string {
	return []string{".ts", ".tsx", ".mts", ".cts"}
}

// grammarFor returns the (language, prepared-query) pair appropriate
// for filePath. .tsx files use the TSX grammar so JSX nodes
// (jsx_element, jsx_self_closing_element) appear in the parse tree
// for the EdgeRendersChild walker; .ts files use the plain TS
// grammar to preserve the `<T>x` type-assertion semantics that the
// TSX grammar would mis-parse as a JSX opening element.
func (e *TypeScriptExtractor) grammarFor(filePath string) (*sitter.Language, *prequery.PreparedQuery) {
	if strings.HasSuffix(strings.ToLower(filePath), ".tsx") {
		return e.tsxLang, e.tsxQAll
	}
	return e.lang, e.qAll
}

// deferredCall holds a call_expression match whose edge can only be
// emitted after every function/method node exists (so funcRanges can
// attribute the call to its enclosing definition) and after the type
// env is fully populated.
type deferredCall struct {
	name     string // identifier callee name (or "" for member calls)
	method   string // method name for member calls
	receiver string // receiver text for member calls
	line     int    // 1-based line of the call_expression
	isMember bool
	// expr is the call_expression node, kept for member calls so the
	// post-pass can inspect arguments for pub/sub topic detection.
	expr *sitter.Node
	// returnUsage is how the call site consumes the return value
	// (basetypes.ReturnUsage* label), classified at capture time and
	// stamped as edge Meta on every EdgeCalls emitted for this site.
	returnUsage string
}

// deferredVar holds a lexical_declaration match whose emission is
// delayed until arrow-function names for the whole file are known
// (otherwise a `const foo = () => {}` would emit both a function and a
// variable node for foo).
type deferredVar struct {
	name    string
	defNode *sitter.Node
	startLn int // 0-based
	endLn   int // 0-based
}

func (e *TypeScriptExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
	lang, qAll := e.grammarFor(filePath)
	tree, err := prequery.ParseFile(src, lang)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	result := &basetypes.ExtractionResult{}

	fileNode := &basetypes.Node{
		ID: filePath, Kind: basetypes.KindFile, Name: filePath,
		FilePath: filePath, StartLine: 1, EndLine: int(root.EndPoint().Row) + 1,
		Language: "typescript",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	imports := map[string]string{}
	arrowNames := map[string]bool{}
	tenv := make(typeEnv)
	annotationSeen := map[string]bool{}

	var calls []deferredCall
	var vars []deferredVar
	// objLiteralMembers maps a top-level object-literal owner name to the
	// member-function node IDs declared inside it — both method shorthand
	// (`{ process() {...} }`) and arrow fields (`{ health: () => ... }`).
	// A later `owner.method()` member call resolves directly to the
	// registered node instead of falling through to name-only resolution,
	// which would otherwise mis-bind to an unrelated free function of the
	// same name elsewhere in the repo.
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
	// importPaths collects every imported module path — including named
	// imports, which emitImport's alias map intentionally skips — so the
	// post-pass can disambiguate generic pub/sub method names and infer
	// the broker transport.
	var importPaths []string
	// classCarries accumulates (class_declaration node, classID) pairs
	// as they're matched, so the post-pass can run a single
	// walkClassMembers per class — covering @Inject consumer edges,
	// NestJS dynamic-module factory providers, and `this.<field>`
	// tenv seeding all in one walk. Replaces three separate walkNodes
	// passes (emitInjectConsumers, emitDynamicModuleBindings,
	// collectThisParamTypesInClass).
	var classCarries []classCarry
	// seenIDs: per-file node-ID collision set. Overload sets (multiple
	// `function foo` signatures, overloaded class methods) build the same
	// base ID; the disambiguator keeps each as a distinct node instead of
	// letting the graph silently overwrite all but one.
	seenIDs := map[string]bool{}

	prequery.EachMatch(qAll, root, src, func(m prequery.QueryResult) {
		switch {
		case m.Captures["func.def"] != nil:
			e.emitFunction(m, filePath, fileID, src, result, seenIDs)

		case m.Captures["arrow.def"] != nil:
			if name := e.emitArrow(m, filePath, fileID, src, result, seenIDs); name != "" {
				arrowNames[name] = true
			}

		case m.Captures["objfn.def"] != nil:
			registerObjMember(e.emitArrowField(m, filePath, fileID, src, result))

		case m.Captures["class.def"] != nil:
			classID := e.emitClass(m, filePath, fileID, src, result)
			def := m.Captures["class.def"]
			if def.Node != nil && classID != "" {
				classCarries = append(classCarries, classCarry{node: def.Node, id: classID})
				emitTSAnnotationEdges(classDecorators(def.Node), classID, filePath, src, result, annotationSeen)
			}

		case m.Captures["iface.def"] != nil:
			e.emitInterface(m, filePath, fileID, src, result)

		case m.Captures["type.def"] != nil:
			e.emitTypeAlias(m, filePath, fileID, src, result)

		case m.Captures["enum.def"] != nil:
			e.emitEnum(m, filePath, fileID, src, result)

		case m.Captures["import.def"] != nil:
			e.emitImport(m, filePath, fileID, src, result, imports)
			if p := m.Captures["import.path"]; p != nil {
				importPaths = append(importPaths, strings.Trim(p.Text, "\"'`"))
			}

		case m.Captures["reexport.def"] != nil:
			e.emitReExport(m, filePath, fileID, src, result)

		case m.Captures["method.def"] != nil:
			registerObjMember(e.emitMethod(m, filePath, src, result, annotationSeen, seenIDs))

		case m.Captures["prop.def"] != nil:
			e.emitClassProperty(m, filePath, src, result, annotationSeen)

		case m.Captures["call.expr"] != nil:
			expr := m.Captures["call.expr"]
			calls = append(calls, deferredCall{
				name:        m.Captures["call.name"].Text,
				line:        expr.StartLine + 1,
				returnUsage: classifyReturnUsage(expr.Node, src, jsTSReturnUsageSpec),
			})

		case m.Captures["callm.expr"] != nil:
			expr := m.Captures["callm.expr"]
			calls = append(calls, deferredCall{
				method:      m.Captures["callm.method"].Text,
				receiver:    m.Captures["callm.receiver"].Text,
				line:        expr.StartLine + 1,
				isMember:    true,
				expr:        expr.Node,
				returnUsage: classifyReturnUsage(expr.Node, src, jsTSReturnUsageSpec),
			})

		case m.Captures["tvar.def"] != nil:
			name := m.Captures["tvar.name"].Text
			if tn := normalizeTypeName(m.Captures["tvar.type"].Text); tn != "" {
				tenv[name] = tn
			}

		case m.Captures["var.def"] != nil:
			def := m.Captures["var.def"]
			vars = append(vars, deferredVar{
				name:    m.Captures["var.name"].Text,
				defNode: def.Node,
				startLn: def.StartLine,
				endLn:   def.EndLine,
			})
		}
	})

	// Tier 0b: single per-class walk dispatching three concerns at
	// once — @Inject consumer edges, NestJS dynamic-module factory
	// providers (forRoot / forFeature / register / *Async), and
	// `this.<field>` tenv seeding from constructor parameter-property
	// shorthand or class field annotations / inject() initializers.
	// Folding the three previous walks into one cuts per-class
	// walkNodes cost by ~3× on NestJS-style class-heavy files.
	for _, cc := range classCarries {
		walkClassMembers(cc.node, src, cc.id, filePath, result, tenv)
	}

	// Tier 1: type inference from `new Expr()` initializers in plain
	// variable declarations. Runs against the already-buffered var
	// matches so we don't re-query the tree.
	for _, v := range vars {
		if _, seen := tenv[v.name]; seen {
			continue
		}
		if v.defNode == nil {
			continue
		}
		walkNodes(v.defNode, func(n *sitter.Node) {
			if n.Type() != "variable_declarator" {
				return
			}
			for i := 0; i < int(n.NamedChildCount()); i++ {
				child := n.NamedChild(i)
				if child.Type() == "new_expression" {
					if tn := inferTypeFromNewExpr(child, src); tn != "" {
						tenv[v.name] = tn
					}
					return
				}
			}
		})
	}

	// Now every function/method node is in result; build the line
	// range map used to attribute calls to their caller.
	funcRanges := buildFuncRanges(result)

	// Instantiation edges: `new Foo(...)` constructs Foo. Emitted as a typed
	// EdgeInstantiates (not a flat call) attributed to the enclosing function,
	// so the resolver lands it on the class and impact/trace see construction.
	walkNodes(root, func(n *sitter.Node) {
		if n.Type() != "new_expression" {
			return
		}
		ctor := n.ChildByFieldName("constructor")
		if ctor == nil {
			for i := 0; i < int(n.NamedChildCount()); i++ {
				c := n.NamedChild(i)
				if t := c.Type(); t == "identifier" || t == "member_expression" || t == "generic_type" {
					ctor = c
					break
				}
			}
		}
		if ctor == nil {
			return
		}
		tname := tsCtorTypeName(ctor, src)
		if tname == "" {
			return
		}
		line := int(n.StartPoint().Row) + 1
		callerID := findEnclosingFunc(funcRanges, line)
		if callerID == "" {
			callerID = filePath
		}
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: callerID, To: "unresolved::" + tname, Kind: basetypes.EdgeInstantiates,
			FilePath: filePath, Line: line, Origin: basetypes.OriginASTResolved,
		})
	})

	// Store-factory destructuring: `const {a,b} = useStore.getState()` binds
	// later bare `a()` / `b()` calls to the store's actions.
	destructured := map[string]string{} // local action name → store binding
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

	for _, c := range calls {
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		if !c.isMember {
			if binding, ok := destructured[c.name]; ok {
				if memberID := objLiteralMembers[binding][c.name]; memberID != "" {
					edge := &basetypes.Edge{
						From: callerID, To: memberID,
						Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
						Origin: basetypes.OriginASTResolved, Confidence: 0.9,
					}
					stampReturnUsage(edge, c.returnUsage)
					result.Edges = append(result.Edges, edge)
					continue
				}
				edge := &basetypes.Edge{
					From: callerID, To: "unresolved::" + c.name,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
					Meta: map[string]any{"via": "store-factory", "store_binding": binding, "store_action": c.name},
				}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				continue
			}
			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::" + c.name,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
			continue
		}
		// Object-literal member call (`api.process()` where
		// `const api = { process() {...} }` is in this file): bind
		// straight to the member-function node. Resolved at extraction —
		// the resolver never sees an `unresolved::` target, so a free
		// function also named `process` in another package can't capture
		// this edge in the name-only fallback.
		if members, ok := objLiteralMembers[c.receiver]; ok {
			if memberID, ok := members[c.method]; ok {
				edge := &basetypes.Edge{
					From: callerID, To: memberID,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
					Origin: basetypes.OriginASTResolved, Confidence: 0.92,
				}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				continue
			}
		}
		// Namespace/default import receiver (e.g. `fs.readFile`): attach
		// the module path so the resolver can classify externally.
		if importPath, ok := imports[c.receiver]; ok {
			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::extern::" + importPath + "::" + c.method,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
			continue
		}
		// Store-factory chained call: `useStore.getState().action()`.
		if binding, ok := jsParseGetStateChain(c.receiver); ok {
			if memberID := objLiteralMembers[binding][c.method]; memberID != "" {
				edge := &basetypes.Edge{
					From: callerID, To: memberID,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
					Origin: basetypes.OriginASTResolved, Confidence: 0.9,
				}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				continue
			}
			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::*." + c.method,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
				Meta: map[string]any{"via": "store-factory", "store_binding": binding, "store_action": c.method},
			}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
			continue
		}
		edge := &basetypes.Edge{
			From: callerID, To: "unresolved::*." + c.method,
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
		}
		if recvType, ok := tenv[c.receiver]; ok {
			edge.Meta = map[string]any{"receiver_type": recvType}
		} else if strings.Contains(c.receiver, ".") || strings.Contains(c.receiver, "(") {
			if chainType := resolveChainType(c.receiver, tenv, result); chainType != "" {
				edge.Meta = map[string]any{"receiver_type": chainType}
			}
		}
		stampReturnUsage(edge, c.returnUsage)
		result.Edges = append(result.Edges, edge)
	}

	for _, v := range vars {
		if arrowNames[v.name] || v.defNode == nil {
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
		result.Nodes = append(result.Nodes, &basetypes.Node{
			ID: id, Kind: basetypes.KindVariable, Name: v.name,
			FilePath: filePath, StartLine: v.startLn + 1, EndLine: v.endLn + 1,
			Language: "typescript",
		})
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines,
			FilePath: filePath, Line: v.startLn + 1,
		})
	}

	// --- Event pub/sub edges ---
	var pubsubEvents []pubsubEvent
	for _, c := range calls {
		if !c.isMember || c.expr == nil {
			continue
		}
		if ev, ok := detectJSPubsubCall(c.expr, c.method, src, importPaths, c.line); ok {
			pubsubEvents = append(pubsubEvents, ev)
		}
	}
	// WebSocket / EventSource real-time client channels.
	pubsubEvents = append(pubsubEvents, detectJSRealtimeEvents(src)...)
	emitPubsubEvents(pubsubEvents,
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, "typescript", result)

	// SQL function call sites (Supabase/PostgREST .rpc('fn')).
	emitSQLCallsiteEdges(src, "typescript",
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	// --- React Native native-module bridge calls ---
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
		edge := &basetypes.Edge{
			From: callerID, To: rnNativePlaceholder(module, c.method),
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			Meta: map[string]any{"via": rnNativeVia, "rn_module": module, "rn_method": c.method},
		}
		stampReturnUsage(edge, c.returnUsage)
		result.Edges = append(result.Edges, edge)
	}

	// --- React Native Fabric / Codegen component spec ---
	emitFabricComponentNodes(src, filePath, "typescript", fileID, result)

	// Test-runner classification (Mocha / Bun-test / Jest / Vitest /
	// node:test / Playwright / Cypress). Stamped on the file node so
	// the indexer's test-edge pass can propagate it to every is_test
	// function/method without re-reading the file.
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
