package languages

import (
	"strings"
	"unicode"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
	"github.com/winezer0/codeindex/parser/tsitter/python"
)

// qPyAll is a single tree-sitter query alternating over every pattern
// the Python extractor needs. One tree walk per file replaces the 10
// `parser.RunQuery` calls the previous design made (each of which
// recompiled its query and ran an independent cursor over the whole
// tree). Capture names are disjoint across patterns so the dispatch in
// Extract can branch on which name is set. Class membership is
// resolved via a strict parent walk on the captured node — the function
// must be a direct child of `block` whose direct parent is
// `class_definition`. This mirrors the legacy `pyQClassMethod` nesting
// (decorated methods land in the free-function bucket — same bug, same
// behaviour).
const qPyAll = `
[
  (function_definition
    name: (identifier) @func.name) @func.def

  (class_definition
    name: (identifier) @class.name) @class.def

  (import_statement
    name: (dotted_name) @import.name) @import.def

  (import_from_statement
    module_name: (dotted_name) @import.module) @importfrom.def

  (import_from_statement
    module_name: (relative_import) @importfrom.rel) @importfrom_rel.def

  (call
    function: (identifier) @call.name) @call.expr

  (call
    function: (attribute
      object: (_) @callattr.receiver
      attribute: (identifier) @callattr.method)) @callattr.expr

  (call
    function: (subscript
      value: (_) @subcall.receiver
      subscript: (_) @subcall.key)) @subcall.expr

  (assignment
    left: (identifier) @var.name) @var.def

  (assignment
    left: (identifier) @tvar.name
    type: (type (identifier) @tvar.type)) @tvar.def

  (assignment
    left: (identifier) @uvar.name
    right: (call
      function: (identifier) @uvar.callee)) @uvar.def
]
`

// PythonExtractor extracts Python source files into graph nodes and edges.
type PythonExtractor struct {
	lang *sitter.Language
	qAll *prequery.PreparedQuery
}

func NewPythonExtractor() *PythonExtractor {
	lang := python.GetLanguage()
	return &PythonExtractor{
		lang: lang,
		qAll: prequery.MustPreparedQuery(qPyAll, lang),
	}
}

func (e *PythonExtractor) Language() string     { return "python" }
func (e *PythonExtractor) Extensions() []string { return []string{".py"} }

// --- Deferred match buffers ----------------------------------------

type pyDeferredCall struct {
	name     string
	receiver string // attribute receiver text
	line     int
	isAttr   bool
	expr     *sitter.Node // for FastAPI Depends() arg lookup
	// dynShape / dynKey tag a dynamic-dispatch blind-spot call shape the
	// resolver cannot bind statically (computed-member obj["foo"]()), so the
	// opt-in speculative synthesizer can fan it to plausible targets. dynKey is
	// the literal method name when the subscript is a string literal.
	dynShape string
	dynKey   string
	// returnUsage is how the call site consumes the return value
	// (basetypes.ReturnUsage* label), classified at capture time and
	// stamped as edge Meta on every EdgeCalls emitted for this site.
	returnUsage string
}

// pyStringLiteralValue returns the unquoted value of a Python string-literal
// token (handling an optional r/f/b/u prefix), or "" when the token is not a
// string literal (e.g. a variable subscript key obj[name]).
func pyStringLiteralValue(tok string) string {
	tok = strings.TrimSpace(tok)
	for len(tok) > 1 {
		switch tok[0] {
		case 'r', 'R', 'f', 'F', 'b', 'B', 'u', 'U':
			if tok[1] == '\'' || tok[1] == '"' {
				tok = tok[1:]
				continue
			}
		}
		break
	}
	if len(tok) >= 2 {
		q := tok[0]
		if (q == '\'' || q == '"') && tok[len(tok)-1] == q {
			return tok[1 : len(tok)-1]
		}
	}
	return ""
}

func (e *PythonExtractor) Extract(filePath string, src []byte) (*basetypes.ExtractionResult, error) {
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
		Language: "python",
	}
	fileID := fileNode.ID
	result.Nodes = append(result.Nodes, fileNode)

	seen := make(map[string]bool)
	annotationSeen := make(map[string]bool)
	imports := map[string]string{} // alias → module path
	tenv := make(typeEnv)
	tenvHasExplicit := make(map[string]bool) // names with Tier 0 type, lock from Tier 1 overwrite

	var calls []pyDeferredCall

	prequery.EachMatch(e.qAll, root, src, func(m prequery.QueryResult) {
		switch {

		case m.Captures["func.def"] != nil:
			e.emitFunction(m, filePath, fileID, src, result, seen, annotationSeen)

		case m.Captures["class.def"] != nil:
			e.emitClass(m, filePath, fileID, src, result, seen, annotationSeen)

		case m.Captures["import.def"] != nil:
			e.emitImport(m, filePath, fileID, src, result, imports)

		case m.Captures["importfrom.def"] != nil:
			e.emitImportFrom(m, filePath, fileID, src, result, imports)

		case m.Captures["importfrom_rel.def"] != nil:
			e.emitImportFromRelative(m, filePath, fileID, src, result, imports)

		case m.Captures["callattr.expr"] != nil:
			expr := m.Captures["callattr.expr"]
			calls = append(calls, pyDeferredCall{
				name:        m.Captures["callattr.method"].Text,
				receiver:    m.Captures["callattr.receiver"].Text,
				line:        expr.StartLine + 1,
				isAttr:      true,
				expr:        expr.Node,
				returnUsage: classifyReturnUsage(expr.Node, src, pyReturnUsageSpec),
			})

		case m.Captures["call.expr"] != nil:
			expr := m.Captures["call.expr"]
			calls = append(calls, pyDeferredCall{
				name:        m.Captures["call.name"].Text,
				line:        expr.StartLine + 1,
				expr:        expr.Node,
				returnUsage: classifyReturnUsage(expr.Node, src, pyReturnUsageSpec),
			})

		case m.Captures["subcall.expr"] != nil:
			// Computed-member call `obj["foo"]()` — a dynamic-dispatch blind
			// spot. Captured for the opt-in speculative synthesizer; emits no
			// edge by itself unless that pass is enabled.
			expr := m.Captures["subcall.expr"]
			dc := pyDeferredCall{
				line:        expr.StartLine + 1,
				expr:        expr.Node,
				dynShape:    "computed_member",
				returnUsage: classifyReturnUsage(expr.Node, src, pyReturnUsageSpec),
			}
			if r := m.Captures["subcall.receiver"]; r != nil {
				dc.receiver = r.Text
			}
			if k := m.Captures["subcall.key"]; k != nil {
				dc.dynKey = pyStringLiteralValue(k.Text)
			}
			calls = append(calls, dc)

		case m.Captures["tvar.def"] != nil:
			// Tier 0: explicit type annotation — overwrite tenv.
			name := m.Captures["tvar.name"].Text
			typeName := normalizePyTypeName(m.Captures["tvar.type"].Text)
			if typeName != "" {
				tenv[name] = typeName
				tenvHasExplicit[name] = true
			}

		case m.Captures["uvar.def"] != nil:
			// Tier 1: constructor-call inference. Only fills in keys
			// that didn't get an explicit type — match the legacy
			// `if _, exists := tenv[name]; exists { continue }` guard.
			name := m.Captures["uvar.name"].Text
			if tenvHasExplicit[name] {
				return
			}
			if _, exists := tenv[name]; exists {
				return
			}
			callee := m.Captures["uvar.callee"].Text
			if callee != "" && unicode.IsUpper(rune(callee[0])) {
				tenv[name] = callee
			}

		case m.Captures["var.def"] != nil:
			e.emitTopLevelVar(m, filePath, fileID, result, seen)
		}
	})

	// All function/method nodes have been emitted; map call sites to
	// their enclosing definition.
	funcRanges := buildFuncRanges(result)
	for _, c := range calls {
		callerID := findEnclosingFunc(funcRanges, c.line)
		if callerID == "" {
			continue
		}
		if c.dynShape != "" {
			// Tagged dynamic-dispatch blind-spot call. The placeholder carries
			// the shape + literal key; the speculative synthesizer (opt-in)
			// fans it to plausible targets.
			meta := map[string]any{"dyn_shape": c.dynShape}
			if c.dynKey != "" {
				meta["dyn_key"] = c.dynKey
			}
			if c.receiver != "" {
				meta["dyn_receiver"] = c.receiver
			}
			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::*",
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line, Meta: meta,
			}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
			continue
		}
		if c.isAttr {
			// Module-qualified call (requests.get, np.array, os.path.join):
			// attach the import path so resolver can classify externally.
			if importPath, ok := lookupPyImport(c.receiver, imports); ok {
				edge := &basetypes.Edge{
					From: callerID, To: "unresolved::extern::" + importPath + "::" + c.name,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
				}
				stampReturnUsage(edge, c.returnUsage)
				result.Edges = append(result.Edges, edge)
				continue
			}

			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::*." + c.name,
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
			continue
		}

		// Plain call. When the call name itself is bound by a
		// `from X import Y [as Z]` (or `import X as Y`) statement,
		// route the edge through the same module-attributed
		// extern stub the attribute-call branch uses — that's
		// what makes `from numpy import array; array(...)` and
		// `import numpy as np; np.array(...)` both attribute to
		// numpy after the resolver post-pass.
		if importPath, ok := lookupPyImport(c.name, imports); ok {
			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::extern::" + importPath + "::" + c.name,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
		} else {
			edge := &basetypes.Edge{
				From: callerID, To: "unresolved::" + c.name,
				Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
			}
			stampReturnUsage(edge, c.returnUsage)
			result.Edges = append(result.Edges, edge)
		}

		// FastAPI dependency injection: Depends(target) — emit a direct
		// edge from the enclosing function to the first identifier
		// argument of Depends so the target shows up as a caller
		// relationship.
		if c.name == "Depends" && c.expr != nil {
			if dep := firstIdentifierArg(c.expr, src); dep != "" {
				result.Edges = append(result.Edges, &basetypes.Edge{
					From: callerID, To: "unresolved::" + dep,
					Kind: basetypes.EdgeCalls, FilePath: filePath, Line: c.line,
					Meta: map[string]any{"via": "fastapi.Depends"},
				})
			}
		}
	}

	// --- Event pub/sub edges ---
	pubsubImportPaths := importPathValues(imports)
	var pubsubEvents []pubsubEvent
	for _, c := range calls {
		if !c.isAttr || c.expr == nil {
			continue
		}
		if ev, ok := detectPyPubsubCall(c.expr, c.name, src, pubsubImportPaths, c.line); ok {
			pubsubEvents = append(pubsubEvents, ev)
		}
	}
	emitPubsubEvents(pubsubEvents,
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, "python", result)

	// SQL function call sites (Supabase .rpc('fn'), SQLAlchemy func.fn()).
	emitSQLCallsiteEdges(src, "python",
		func(line int) string { return findEnclosingFunc(funcRanges, line) },
		filePath, result)

	MaybeEnrichDatabricks(filePath, fileID, src, result)

	captureValueRefCandidates(result, root, filePath, src)
	captureFnValueCandidates(result, root, filePath, src)
	return result, nil
}
