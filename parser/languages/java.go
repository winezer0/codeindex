package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/java"
)

// qJavaAll is a single tree-sitter query alternating over every pattern
// the Java extractor needs. One tree walk per file replaces the 13
// `parser.RunQuery` calls the previous design made (each of which
// recompiled its query and ran an independent cursor over the whole
// tree). Capture names are disjoint across patterns so the dispatch in
// Extract can branch on which name is set. Class/interface/enum
// membership is resolved via a parent walk on the captured node rather
// than nested queries — same behaviour, one cursor pass.
const qJavaAll = `
[
  (class_declaration
    name: (identifier) @class.name) @class.def

  (interface_declaration
    name: (identifier) @iface.name) @iface.def

  (annotation_type_declaration
    name: (identifier) @iface.name) @iface.def

  (enum_declaration
    name: (identifier) @enum.name) @enum.def

  (object_creation_expression
    (class_body)) @anon.def

  (method_declaration
    name: (identifier) @method.name) @method.def

  (constructor_declaration
    name: (identifier) @ctor.name) @ctor.def

  (enum_constant
    name: (identifier) @enum_member.name) @enum_member.def

  (field_declaration
    type: (_) @fvar.type
    declarator: (variable_declarator
      name: (identifier) @fvar.name)) @fvar.def

  (local_variable_declaration
    type: (_) @lvar.type
    declarator: (variable_declarator
      name: (identifier) @lvar.name)) @lvar.def

  (import_declaration
    (scoped_identifier) @import.path) @import.def

  (method_invocation
    name: (identifier) @call.name) @call.expr

  (method_invocation
    object: (_) @callm.receiver
    name: (identifier) @callm.method) @callm.expr
]
`

// JavaExtractor extracts Java source files into graph nodes and edges.
type JavaExtractor struct {
	lang *sitter.Language
	qAll *prequery.PreparedQuery
	// javaInvokers / javaInvokerMethods configure the Temporal invoker
	// detector (corporate, per-repo), installed via SetTemporalInvokers /
	// ConfigureTemporalJavaInvokers. javaInvokers holds invoker class
	// simple-names; javaInvokerMethods the dispatch method names (defaults to
	// javaInvokerDefaultMethods when nil). Empty javaInvokers → detection OFF.
	javaInvokers       map[string]bool
	javaInvokerMethods map[string]bool
}

func NewJavaExtractor() *JavaExtractor {
	lang := java.GetLanguage()
	return &JavaExtractor{
		lang: lang,
		qAll: prequery.MustPreparedQuery(qJavaAll, lang),
	}
}

// SetTemporalInvokers installs the per-repo corporate Temporal invoker config:
// `invokers` are invoker class simple-names; `methods` overrides the default
// dispatch method names (nil/empty → defaults). Stored as sets for O(1) lookup.
// Called once during extractor registration; must not race with Extract.
func (e *JavaExtractor) SetTemporalInvokers(invokers, methods []string) {
	e.javaInvokers = toLowerableSet(invokers, false)
	if len(methods) == 0 {
		e.javaInvokerMethods = nil
	} else {
		e.javaInvokerMethods = toLowerableSet(methods, false)
	}
}

// toLowerableSet builds a presence set; when lower is true keys are lower-cased.
func toLowerableSet(in []string, lower bool) map[string]bool {
	if len(in) == 0 {
		return nil
	}
	m := make(map[string]bool, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			if lower {
				s = strings.ToLower(s)
			}
			m[s] = true
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func (e *JavaExtractor) Language() string     { return "java" }
func (e *JavaExtractor) Extensions() []string { return []string{".java"} }

// --- Deferred match buffers ----------------------------------------

type javaDeferredCall struct {
	name       string // method name
	receiver   string // selector receiver text (empty for plain call)
	line       int    // 1-based call_expression start line
	isSelector bool
	// tempStartWorkflow is the workflow type name when this call starts a
	// Temporal workflow (`client.newWorkflowStub(OrderWorkflow.class, …)`
	// or `newUntypedWorkflowStub("OrderWorkflow")`). A via=temporal.start
	// edge keyed by this name is emitted in the post-pass, and the
	// resolver cross-resolves it to the workflow's implementation (which
	// may live in a Go repo).
	tempStartWorkflow string
	// tempSignalKind / tempSignalName carry an outbound signal-send /
	// query-call on an untyped WorkflowStub (stub.signal("name", …) /
	// stub.query("name", …)). Emitted in the post-pass only when the
	// receiver's inferred type is WorkflowStub, to keep the common
	// "signal"/"query" method names from false-matching.
	tempSignalKind string
	tempSignalName string
	// returnUsage is how the call site consumes the return value
	// (basetypes.ReturnUsage* label), classified at capture time and
	// stamped as edge Meta on the EdgeCalls emitted for this site.
	returnUsage string
	// callNode is the method_invocation node, retained for argument
	// inspection by the Temporal invoker detector (emitJavaTemporalInvoker).
	callNode *sitter.Node
}

// javaDeferredVar buffers a variable declaration for the post-pass
// type-environment build. The legacy extractor materialised the env in
// three ordered tiers (lvar explicit, then fvar explicit-no-overwrite,
// then lvar `new Foo()` inference); document-order dispatch alone can't
// reproduce that precedence, so we buffer and resolve at the end.
type javaDeferredVar struct {
	name     string
	explicit string // normalized type from explicit annotation, "" if none
	defNode  *sitter.Node
	isLocal  bool
}

func (e *JavaExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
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
		Language: "java",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)
	annotationSeen := make(map[string]bool)
	ifaceMethods := make(map[string][]string)  // interface name → declared method names
	rnModules := extractJavaRNModuleNames(src) // class → React Native JS module name
	importsByName := collectJavaImportMap(root, src)

	var calls []javaDeferredCall
	var varBuf []javaDeferredVar

	prequery.EachMatch(e.qAll, root, src, func(m prequery.QueryResult) {
		switch {

		case m.Captures["class.def"] != nil:
			e.emitClass(m, filePath, fileID, src, result, seen, annotationSeen, importsByName)

		case m.Captures["iface.def"] != nil:
			e.emitInterface(m, filePath, fileID, src, result, seen, annotationSeen)

		case m.Captures["enum.def"] != nil:
			e.emitEnum(m, filePath, fileID, src, result, seen, annotationSeen)

		case m.Captures["anon.def"] != nil:
			e.emitAnonymousClass(m, filePath, fileID, src, result, seen)

		case m.Captures["method.def"] != nil:
			e.emitMethod(m, filePath, fileID, src, result, seen, annotationSeen, ifaceMethods, rnModules)

		case m.Captures["ctor.def"] != nil:
			e.emitConstructor(m, filePath, fileID, src, result, seen)

		case m.Captures["enum_member.def"] != nil:
			e.emitEnumMember(m, filePath, src, result)

		case m.Captures["fvar.def"] != nil:
			e.emitField(m, filePath, fileID, src, result, seen)
			// Always buffer for tenv post-pass — interface and enum
			// fields contribute to the type env even though they're
			// not emitted as graph nodes.
			varBuf = append(varBuf, javaDeferredVar{
				name:     m.Captures["fvar.name"].Text,
				explicit: normalizeJavaTypeName(m.Captures["fvar.type"].Text),
				defNode:  m.Captures["fvar.def"].Node,
				isLocal:  false,
			})

		case m.Captures["lvar.def"] != nil:
			varBuf = append(varBuf, javaDeferredVar{
				name:     m.Captures["lvar.name"].Text,
				explicit: normalizeJavaTypeName(m.Captures["lvar.type"].Text),
				defNode:  m.Captures["lvar.def"].Node,
				isLocal:  true,
			})

		case m.Captures["import.def"] != nil:
			e.emitImport(m, filePath, fileID, result)

		case m.Captures["callm.expr"] != nil:
			expr := m.Captures["callm.expr"]
			method := m.Captures["callm.method"].Text
			dc := javaDeferredCall{
				name:        method,
				receiver:    m.Captures["callm.receiver"].Text,
				line:        expr.StartLine + 1,
				isSelector:  true,
				returnUsage: classifyReturnUsage(expr.Node, src, javaReturnUsageSpec),
				callNode:    expr.Node,
			}
			if wf := javaTemporalStartWorkflowName(expr.Node, method, src); wf != "" {
				dc.tempStartWorkflow = wf
			}
			if sk, sn := javaTemporalSignalQuery(expr.Node, method, src); sk != "" {
				dc.tempSignalKind, dc.tempSignalName = sk, sn
			}
			calls = append(calls, dc)

		case m.Captures["call.expr"] != nil:
			expr := m.Captures["call.expr"]
			// Only emit the plain-call edge for unqualified calls. Member
			// calls (`foo.bar()`) are handled by callm.expr; emitting both
			// would duplicate EdgeCalls edges.
			if expr.Node != nil && expr.Node.ChildByFieldName("object") != nil {
				return
			}
			calls = append(calls, javaDeferredCall{
				name:        m.Captures["call.name"].Text,
				line:        expr.StartLine + 1,
				returnUsage: classifyReturnUsage(expr.Node, src, javaReturnUsageSpec),
			})
		}
	})

	// Stamp interface method names onto interface nodes' Meta["methods"]
	// for IMPLEMENTS inference.
	for _, n := range result.Nodes {
		if n.Kind != basetypes.KindInterface {
			continue
		}
		if methods, ok := ifaceMethods[n.Name]; ok {
			if n.Meta == nil {
				n.Meta = make(map[string]any)
			}
			n.Meta["methods"] = methods
		}
	}

	// Build type environment in the same precedence the legacy code used:
	//   1. lvar Tier 0 — explicit annotation (overwrites prior key)
	//   2. fvar Tier 0 — explicit annotation (no overwrite)
	//   3. lvar Tier 1 — walk defNode for object_creation_expression
	tenv := make(typeEnv)
	for _, v := range varBuf {
		if v.isLocal && v.explicit != "" {
			tenv[v.name] = v.explicit
		}
	}
	for _, v := range varBuf {
		if v.isLocal {
			continue
		}
		if v.explicit == "" {
			continue
		}
		if _, exists := tenv[v.name]; exists {
			continue
		}
		tenv[v.name] = v.explicit
	}
	for _, v := range varBuf {
		if !v.isLocal {
			continue
		}
		if _, exists := tenv[v.name]; exists {
			continue
		}
		if v.defNode == nil {
			continue
		}
		walkNodes(v.defNode, func(n *sitter.Node) {
			if n.Type() == "object_creation_expression" {
				typeName := inferTypeFromJavaNewExpr(n, src)
				if typeName != "" {
					tenv[v.name] = typeName
				}
			}
		})
	}

	// All function/method nodes have been emitted; map call sites to
	// their enclosing definition.
	funcRanges := buildFuncRanges(result)
	// @Value("${key:Default}") fields → their literal defaults, for invoker
	// dispatch through a Spring-injected field (built only when invoker
	// detection is configured).
	var valueFields map[string]string
	if len(e.javaInvokers) > 0 {
		valueFields = javaCollectValueFields(varBuf, src)
	}
	for _, c := range calls {
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		// Temporal invoker dispatch (`invoker.invokeAsync("Wf", …)`): emit a
		// via=temporal.stub edge instead of the generic call edge. No-op unless
		// java_temporal_invokers is configured.
		if e.emitJavaTemporalInvoker(c, callerID, tenv, valueFields, filePath, src, result) {
			continue
		}
		edge := &basetypes.Edge{
			From: callerID, To: "unresolved::*." + c.name,
			Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
		}
		if c.isSelector {
			if recvType, ok := tenv[c.receiver]; ok {
				edge.Meta = map[string]any{"receiver_type": recvType}
			} else if strings.Contains(c.receiver, ".") || strings.Contains(c.receiver, "(") {
				if chainType := resolveChainType(c.receiver, tenv, result); chainType != "" {
					edge.Meta = map[string]any{"receiver_type": chainType}
				}
			}
		}
		stampReturnUsage(edge, c.returnUsage)
		result.Edges = append(result.Edges, edge)

		// Temporal workflow START (consumer side): emit a via=temporal.start
		// edge keyed by the workflow type name. The resolver cross-resolves
		// it to the registered workflow — which may be implemented in a Go
		// repo — so get_callers on that workflow surfaces this Java service.
		if c.tempStartWorkflow != "" {
			startEdge := &basetypes.Edge{
				From: callerID, To: "unresolved::temporal::workflow::" + c.tempStartWorkflow,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
				Meta: map[string]any{
					"via":           "temporal.start",
					"temporal_kind": "workflow",
					"temporal_name": c.tempStartWorkflow,
				},
			}
			stampReturnUsage(startEdge, c.returnUsage)
			result.Edges = append(result.Edges, startEdge)
		}
		// Outbound signal-send / query-call on an untyped WorkflowStub,
		// symmetric with the Go side (#81). Gated on the receiver's inferred
		// type being WorkflowStub so the common "signal"/"query" method
		// names don't false-match arbitrary code.
		if c.tempSignalKind != "" && tenv[c.receiver] == "WorkflowStub" {
			via := "temporal.signal-send"
			if c.tempSignalKind == "query" {
				via = "temporal.query-call"
			}
			signalEdge := &basetypes.Edge{
				From: callerID, To: "unresolved::*." + c.name,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
				Meta: map[string]any{
					"via":           via,
					"temporal_kind": c.tempSignalKind,
					"temporal_name": c.tempSignalName,
				},
			}
			stampReturnUsage(signalEdge, c.returnUsage)
			result.Edges = append(result.Edges, signalEdge)
		}
	}

	// React Native Fabric / Paper view managers: a class with @ReactProp
	// methods backs a JS component. Emit a component node so the Fabric
	// synthesizer can link it to the codegen TS spec.
	for _, fm := range extractJavaFabricManagers(src, rnModules) {
		id := filePath + "::fabric:" + fm.component
		if seen[id] {
			continue
		}
		seen[id] = true
		node := &basetypes.Node{
			ID: id, Kind: basetypes.KindType, Name: fm.component,
			FilePath: filePath, StartLine: fm.line, EndLine: fm.line,
			Language: "java",
			Meta:     map[string]any{"fabric_component": fm.component, "fabric_native": "java"},
		}
		if len(fm.props) > 0 {
			node.Meta["fabric_props"] = fm.props
		}
		result.Nodes = append(result.Nodes, node)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From: fileID, To: id, Kind: basetypes.EdgeDefines, FilePath: filePath, Line: fm.line,
		})
	}

	stampScopePkg(result, javaPackageName(root, src))
	captureValueRefCandidates(result, root, filePath, src)
	captureFnValueCandidates(result, root, filePath, src)

	// Spring @Value / @ConfigurationProperties property reads → resolver hints
	// for the application.yml/.properties config-key graph.
	mineSpringConfigReads(src, result)

	return result, nil
}
