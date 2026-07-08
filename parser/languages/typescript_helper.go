package languages

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/parser/prequery"
	sitter "github.com/winezer0/codeindex/parser/tsitter"
)

// --- helpers (unchanged) ---------------------------------------------

// extractTSInterfaceMethods walks children of an interface_declaration
// node to find method_signature and property_signature entries and
// returns their names.
func extractTSInterfaceMethods(ifaceNode *sitter.Node, src []byte) []string {
	var methods []string
	var body *sitter.Node
	for i := 0; i < int(ifaceNode.NamedChildCount()); i++ {
		child := ifaceNode.NamedChild(i)
		if child.Type() == "interface_body" || child.Type() == "object_type" {
			body = child
			break
		}
	}
	if body == nil {
		return methods
	}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		child := body.NamedChild(i)
		switch child.Type() {
		case "method_signature", "property_signature":
			for j := 0; j < int(child.NamedChildCount()); j++ {
				nameNode := child.NamedChild(j)
				if nameNode.Type() == "property_identifier" {
					methods = append(methods, nameNode.Content(src))
					break
				}
			}
		}
	}
	return methods
}

// emitModuleBindings walks a class_declaration's decorators, finds the
// @Module(...) decorator (if any), and emits one EdgeProvides edge per
// `{ provide: X, useClass: Y }` entry in its `providers` array. The
// edge points from the module class to the concrete implementation Y;
// Meta["provides_for"] names the abstract type X so the resolver can
// prefer Y when a call's receiver_type is X. Non-useClass providers
// (useValue / useFactory / useExisting / bare class references) are
// skipped here — they'll be handled by the @Inject(TOKEN) feature.
func emitModuleBindings(classNode *sitter.Node, src []byte, classID, filePath string, result *basetypes.ExtractionResult) {
	decorators := classDecorators(classNode)
	for _, dec := range decorators {
		call := nestDecoratorCall(dec)
		if call == nil {
			continue
		}
		fn := call.ChildByFieldName("function")
		if fn == nil || fn.Type() != "identifier" || fn.Content(src) != "Module" {
			continue
		}
		args := call.ChildByFieldName("arguments")
		if args == nil {
			continue
		}
		var config *sitter.Node
		for i := 0; i < int(args.NamedChildCount()); i++ {
			c := args.NamedChild(i)
			if c != nil && c.Type() == "object" {
				config = c
				break
			}
		}
		if config == nil {
			continue
		}
		emitProvidersFromObject(config, src, classID, filePath, result, "@Module")
	}
	// Dynamic-module factory bindings (forRoot/forFeature/register/*Async)
	// are emitted by walkClassMembers in the post-pass — same walkNodes
	// pass that handles @Inject consumers and `this.<field>` tenv
	// seeding.
}

func emitProvidersFromObject(config *sitter.Node, src []byte, classID, filePath string, result *basetypes.ExtractionResult, originTag string) {
	providersNode := objectFieldValue(config, src, "providers")
	if providersNode == nil || providersNode.Type() != "array" {
		return
	}
	for i := 0; i < int(providersNode.NamedChildCount()); i++ {
		entry := providersNode.NamedChild(i)
		if entry == nil || entry.Type() != "object" {
			continue
		}
		abstract := objectFieldToken(entry, src, "provide")
		if abstract == "" {
			continue
		}
		if concrete := objectFieldIdentifier(entry, src, "useClass"); concrete != "" {
			result.Edges = append(result.Edges, &basetypes.Edge{
				From:     classID,
				To:       "unresolved::" + concrete,
				Kind:     basetypes.EdgeProvides,
				FilePath: filePath,
				Line:     int(entry.StartPoint().Row) + 1,
				Meta: map[string]any{
					"provides_for": abstract,
					"binding":      "useClass",
					"origin":       originTag,
				},
			})
			continue
		}
		for _, variant := range []string{"useValue", "useFactory", "useExisting"} {
			if objectFieldValue(entry, src, variant) == nil {
				continue
			}
			result.Edges = append(result.Edges, &basetypes.Edge{
				From:     classID,
				To:       "unresolved::" + abstract,
				Kind:     basetypes.EdgeProvides,
				FilePath: filePath,
				Line:     int(entry.StartPoint().Row) + 1,
				Meta: map[string]any{
					"di_token": abstract,
					"binding":  variant,
					"origin":   originTag,
				},
			})
			break
		}
	}
}

var dynamicModuleMethods = map[string]struct{}{
	"forRoot":         {},
	"forRootAsync":    {},
	"forFeature":      {},
	"forFeatureAsync": {},
	"register":        {},
	"registerAsync":   {},
}

// classCarry pairs a class_declaration node with the classID
// derived from the main-pass match, so the post-pass can dispatch
// per-member work without re-deriving the ID. See walkClassMembers.
type classCarry struct {
	node *sitter.Node
	id   string
}

// walkClassMembers walks a class subtree exactly once and dispatches
// every per-member concern in one pass:
//
//   - constructor parameters → @Inject(TOKEN) decorators emit
//     EdgeConsumes; TS parameter-property shorthand seeds
//     tenv["this.<name>"] from the explicit type annotation.
//   - public_field_definition → field-level @Inject decorators
//     emit EdgeConsumes; field type annotation OR `inject(...)`
//     initializer seeds tenv["this.<name>"].
//   - static factory methods named forRoot / forFeature /
//     register / *Async (NestJS DynamicModule pattern) → emit
//     EdgeProvides for each `{ provide, useClass }` entry in the
//     returned object.
//
// Replaces three previous walkNodes passes (emitInjectConsumers,
// emitDynamicModuleBindings, collectThisParamTypesInClass).
func walkClassMembers(classNode *sitter.Node, src []byte, classID, filePath string, result *basetypes.ExtractionResult, tenv typeEnv) {
	seenInject := make(map[string]struct{})
	walkNodes(classNode, func(n *sitter.Node) {
		switch n.Type() {
		case "method_definition":
			nameNode := n.ChildByFieldName("name")
			if nameNode == nil {
				return
			}
			methodName := nameNode.Content(src)
			if methodName == "constructor" {
				dispatchConstructorMembers(n, src, classID, filePath, result, tenv, seenInject)
				return
			}
			// NestJS DynamicModule factory: only static methods named
			// from the dynamicModuleMethods set qualify.
			if _, ok := dynamicModuleMethods[methodName]; !ok {
				return
			}
			if !methodIsStatic(n) {
				return
			}
			body := n.ChildByFieldName("body")
			if body == nil {
				return
			}
			cfg := findReturnedConfigObject(body)
			if cfg == nil {
				return
			}
			emitProvidersFromObject(cfg, src, classID, filePath, result, methodName)

		case "public_field_definition":
			dispatchClassField(n, src, classID, filePath, result, tenv, seenInject)
		}
	})
}

// dispatchConstructorMembers handles both @Inject(TOKEN) decorators
// on constructor parameters AND tenv seeding from TS parameter-
// property shorthand (`constructor(private readonly foo: Bar) {}`).
func dispatchConstructorMembers(method *sitter.Node, src []byte, classID, filePath string, result *basetypes.ExtractionResult, tenv typeEnv, seenInject map[string]struct{}) {
	params := method.ChildByFieldName("parameters")
	if params == nil {
		return
	}
	for i := 0; i < int(params.NamedChildCount()); i++ {
		p := params.NamedChild(i)
		if p == nil {
			continue
		}
		// @Inject decorator on the parameter → consumer edge.
		for j := 0; j < int(p.ChildCount()); j++ {
			c := p.Child(j)
			if c != nil && c.Type() == "decorator" {
				emitInjectFromDecorator(c, src, classID, filePath, result, seenInject)
			}
		}
		// Parameter-property shorthand → tenv["this.<name>"].
		if p.Type() != "required_parameter" && p.Type() != "optional_parameter" {
			continue
		}
		if !hasParameterPropertyModifier(p) {
			continue
		}
		paramName := paramIdentifier(p, src)
		if paramName == "" {
			continue
		}
		typeName := paramTypeAnnotation(p, src)
		if typeName == "" {
			continue
		}
		tenv["this."+paramName] = typeName
	}
}

// dispatchClassField handles both @Inject decorators and tenv
// seeding for a public_field_definition. tenv prefers an explicit
// type annotation; falls back to the type inferred from an
// `inject(Foo)` initializer.
func dispatchClassField(field *sitter.Node, src []byte, classID, filePath string, result *basetypes.ExtractionResult, tenv typeEnv, seenInject map[string]struct{}) {
	for i := 0; i < int(field.ChildCount()); i++ {
		c := field.Child(i)
		if c != nil && c.Type() == "decorator" {
			emitInjectFromDecorator(c, src, classID, filePath, result, seenInject)
		}
	}
	name := classFieldName(field, src)
	if name == "" {
		return
	}
	if t := classFieldTypeAnnotation(field, src); t != "" {
		tenv["this."+name] = t
		return
	}
	if t := injectInitializerType(field, src); t != "" {
		tenv["this."+name] = t
	}
}

// emitInjectFromDecorator emits one EdgeConsumes for an @Inject(TOKEN)
// decorator, deduping against seenInject so multiple @Inject sites
// for the same token (constructor + field) don't double-emit.
func emitInjectFromDecorator(dec *sitter.Node, src []byte, classID, filePath string, result *basetypes.ExtractionResult, seenInject map[string]struct{}) {
	tok := injectDecoratorArg(dec, src)
	if tok == "" {
		return
	}
	if _, dup := seenInject[tok]; dup {
		return
	}
	seenInject[tok] = struct{}{}
	result.Edges = append(result.Edges, &basetypes.Edge{
		From:     classID,
		To:       "unresolved::" + tok,
		Kind:     basetypes.EdgeConsumes,
		FilePath: filePath,
		Line:     int(dec.StartPoint().Row) + 1,
		Meta: map[string]any{
			"di_token": tok,
			"via":      "@Inject",
		},
	})
}

// findReturnedConfigObject finds the first object literal returned
// from a static factory method's body (NestJS DynamicModule shape).
// Inner walkNodes is bounded by method body, which is small.
func findReturnedConfigObject(body *sitter.Node) *sitter.Node {
	var cfg *sitter.Node
	walkNodes(body, func(m *sitter.Node) {
		if cfg != nil || m.Type() != "return_statement" {
			return
		}
		for i := 0; i < int(m.NamedChildCount()); i++ {
			c := m.NamedChild(i)
			if c != nil && c.Type() == "object" {
				cfg = c
				return
			}
		}
	})
	return cfg
}

func methodIsStatic(m *sitter.Node) bool {
	for i := 0; i < int(m.ChildCount()); i++ {
		c := m.Child(i)
		if c != nil && c.Type() == "static" {
			return true
		}
	}
	return false
}

func classDecorators(classNode *sitter.Node) []*sitter.Node {
	var decs []*sitter.Node
	for i := 0; i < int(classNode.ChildCount()); i++ {
		c := classNode.Child(i)
		if c != nil && c.Type() == "decorator" {
			decs = append(decs, c)
		}
	}
	parent := classNode.Parent()
	if parent != nil && parent.Type() == "export_statement" {
		for i := 0; i < int(parent.ChildCount()); i++ {
			c := parent.Child(i)
			if c != nil && c.Type() == "decorator" {
				decs = append(decs, c)
			}
		}
	}
	return decs
}

// tsDecoratorNameAndArgs reads a `decorator` AST node and returns the
// bare decorator name (no leading "@") plus the verbatim argument
// string between the call's outermost parens (or "" when the
// decorator is a bare identifier with no call). Returns "", "" on
// nodes that don't look like decorators.
func tsDecoratorNameAndArgs(dec *sitter.Node, src []byte) (string, string) {
	if dec == nil {
		return "", ""
	}
	// The first named child of a decorator node is typically either an
	// identifier (`@Foo`), a member_expression (`@Foo.bar`), or a
	// call_expression (`@Foo(...)`).
	for i := 0; i < int(dec.NamedChildCount()); i++ {
		c := dec.NamedChild(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "identifier":
			return c.Content(src), ""
		case "member_expression":
			return c.Content(src), ""
		case "call_expression":
			fn := c.ChildByFieldName("function")
			args := c.ChildByFieldName("arguments")
			name := ""
			if fn != nil {
				name = fn.Content(src)
			}
			argText := ""
			if args != nil {
				argText = args.Content(src)
				argText = strings.TrimPrefix(argText, "(")
				argText = strings.TrimSuffix(argText, ")")
			}
			return name, argText
		}
	}
	return "", ""
}

// emitTSAnnotationEdges walks a slice of decorator AST nodes and emits
// an EdgeAnnotated edge from `fromID` for each one, sharing one
// synthetic annotation node per (lang, decorator-name) pair via `seen`.
func emitTSAnnotationEdges(decs []*sitter.Node, fromID, filePath string, src []byte, result *basetypes.ExtractionResult, seen map[string]bool) {
	for _, dec := range decs {
		name, args := tsDecoratorNameAndArgs(dec, src)
		if name == "" {
			continue
		}
		EmitAnnotationEdge(fromID, "typescript", name, args, filePath, int(dec.StartPoint().Row)+1, result, seen)
	}
}

func objectFieldValue(objNode *sitter.Node, src []byte, name string) *sitter.Node {
	for i := 0; i < int(objNode.NamedChildCount()); i++ {
		p := objNode.NamedChild(i)
		if p == nil || p.Type() != "pair" {
			continue
		}
		key := p.ChildByFieldName("key")
		if key == nil {
			continue
		}
		if key.Content(src) != name {
			continue
		}
		return p.ChildByFieldName("value")
	}
	return nil
}

func objectFieldIdentifier(objNode *sitter.Node, src []byte, name string) string {
	v := objectFieldValue(objNode, src, name)
	if v == nil || v.Type() != "identifier" {
		return ""
	}
	return v.Content(src)
}

func objectFieldToken(objNode *sitter.Node, src []byte, name string) string {
	v := objectFieldValue(objNode, src, name)
	if v == nil {
		return ""
	}
	switch v.Type() {
	case "identifier":
		return v.Content(src)
	case "string":
		s := v.Content(src)
		if len(s) >= 2 {
			return s[1 : len(s)-1]
		}
	}
	return ""
}

func injectDecoratorArg(dec *sitter.Node, src []byte) string {
	call := nestDecoratorCall(dec)
	if call == nil {
		return ""
	}
	fn := call.ChildByFieldName("function")
	if fn == nil || fn.Type() != "identifier" || fn.Content(src) != "Inject" {
		return ""
	}
	args := call.ChildByFieldName("arguments")
	if args == nil {
		return ""
	}
	for i := 0; i < int(args.NamedChildCount()); i++ {
		arg := args.NamedChild(i)
		if arg == nil {
			continue
		}
		switch arg.Type() {
		case "identifier":
			return arg.Content(src)
		case "string":
			s := arg.Content(src)
			if len(s) >= 2 {
				return s[1 : len(s)-1]
			}
		}
	}
	return ""
}

var nestDispatchDecorators = map[string]string{
	"UseGuards":       "canActivate",
	"UseInterceptors": "intercept",
	"UseFilters":      "catch",
	"UsePipes":        "transform",
}

func emitDispatchFromDecorator(dec *sitter.Node, src []byte, methodID, filePath string, result *basetypes.ExtractionResult) {
	callNode := nestDecoratorCall(dec)
	if callNode == nil {
		return
	}
	fn := callNode.ChildByFieldName("function")
	if fn == nil || fn.Type() != "identifier" {
		return
	}
	entryMethod, ok := nestDispatchDecorators[fn.Content(src)]
	if !ok {
		return
	}
	args := callNode.ChildByFieldName("arguments")
	if args == nil {
		return
	}
	for j := 0; j < int(args.NamedChildCount()); j++ {
		arg := args.NamedChild(j)
		if arg == nil || arg.Type() != "identifier" {
			continue
		}
		argClass := arg.Content(src)
		result.Edges = append(result.Edges, &basetypes.Edge{
			From:     methodID,
			To:       "unresolved::*." + entryMethod,
			Kind:     basetypes.EdgeCalls,
			FilePath: filePath,
			Line:     int(dec.StartPoint().Row) + 1,
			Meta: map[string]any{
				"receiver_type":      argClass,
				"dispatch_decorator": fn.Content(src),
			},
		})
	}
}

func nestDecoratorCall(dec *sitter.Node) *sitter.Node {
	for i := 0; i < int(dec.NamedChildCount()); i++ {
		c := dec.NamedChild(i)
		if c != nil && c.Type() == "call_expression" {
			return c
		}
	}
	return nil
}

func classFieldName(field *sitter.Node, src []byte) string {
	nameNode := field.ChildByFieldName("name")
	if nameNode == nil || nameNode.Type() != "property_identifier" {
		return ""
	}
	return nameNode.Content(src)
}

func classFieldTypeAnnotation(field *sitter.Node, src []byte) string {
	for i := 0; i < int(field.NamedChildCount()); i++ {
		c := field.NamedChild(i)
		if c == nil || c.Type() != "type_annotation" {
			continue
		}
		for j := 0; j < int(c.NamedChildCount()); j++ {
			tn := c.NamedChild(j)
			if tn == nil {
				continue
			}
			return normalizeTypeName(tn.Content(src))
		}
	}
	return ""
}

func injectInitializerType(field *sitter.Node, src []byte) string {
	value := field.ChildByFieldName("value")
	if value == nil || value.Type() != "call_expression" {
		return ""
	}
	fn := value.ChildByFieldName("function")
	if fn == nil || fn.Type() != "identifier" || fn.Content(src) != "inject" {
		return ""
	}
	args := value.ChildByFieldName("arguments")
	if args == nil {
		return ""
	}
	for i := 0; i < int(args.NamedChildCount()); i++ {
		arg := args.NamedChild(i)
		if arg == nil {
			continue
		}
		if arg.Type() == "identifier" {
			return arg.Content(src)
		}
		return ""
	}
	return ""
}

func hasParameterPropertyModifier(p *sitter.Node) bool {
	for i := 0; i < int(p.ChildCount()); i++ {
		c := p.Child(i)
		if c == nil {
			continue
		}
		switch c.Type() {
		case "accessibility_modifier", "readonly":
			return true
		case "override_modifier":
			// `override` can accompany a visibility modifier; keep scanning.
		}
	}
	return false
}

func paramIdentifier(p *sitter.Node, src []byte) string {
	pattern := p.ChildByFieldName("pattern")
	if pattern != nil && pattern.Type() == "identifier" {
		return pattern.Content(src)
	}
	for i := 0; i < int(p.NamedChildCount()); i++ {
		c := p.NamedChild(i)
		if c != nil && c.Type() == "identifier" {
			return c.Content(src)
		}
	}
	return ""
}

func paramTypeAnnotation(p *sitter.Node, src []byte) string {
	ta := p.ChildByFieldName("type")
	if ta == nil {
		for i := 0; i < int(p.NamedChildCount()); i++ {
			c := p.NamedChild(i)
			if c != nil && c.Type() == "type_annotation" {
				ta = c
				break
			}
		}
	}
	if ta == nil {
		return ""
	}
	for i := 0; i < int(ta.NamedChildCount()); i++ {
		c := ta.NamedChild(i)
		if c == nil {
			continue
		}
		return normalizeTypeName(c.Content(src))
	}
	return ""
}

// normalizeTypeName strips generics, arrays, and nullable markers.
// "User" → "User", "User[]" → "User", "User<T>" → "User",
// "User | null" → "User".
func normalizeTypeName(t string) string {
	t = strings.TrimSpace(t)
	t = strings.TrimSuffix(t, "[]")
	if idx := strings.Index(t, "<"); idx > 0 {
		t = t[:idx]
	}
	if idx := strings.Index(t, " |"); idx > 0 {
		t = t[:idx]
	}
	switch t {
	case "string", "number", "boolean", "void", "any", "unknown", "never", "null", "undefined":
		return ""
	}
	if t == "" || (t[0] >= 'a' && t[0] <= 'z') {
		return ""
	}
	return t
}

// tsDocStartRow returns the 0-based row from which to scan for a doc
// comment, plus whether the captured declaration sits inside an
// `export_statement` (so emit* can also set visibility correctly).
//
// JSDoc/leading line comments live above the OUTERMOST wrapping
// statement: when a `function_declaration` is wrapped in
// `export_statement`, the doc block sits above the `export` keyword,
// not above `function`. Scanning from the inner declaration's row
// works in practice because tree-sitter's typescript grammar reports
// the inner row as the same as the export-statement row when they
// share a line, but for multi-line wrappers this fix-up matters.
func tsDocStartRow(def *prequery.CapturedNode) (int, bool) {
	if def == nil || def.Node == nil {
		if def != nil {
			return def.StartLine, false
		}
		return 0, false
	}
	parent := def.Node.Parent()
	if parent != nil && parent.Type() == "export_statement" {
		return int(parent.StartPoint().Row), true
	}
	return def.StartLine, false
}

func tsTopLevelVisibility(exported bool) string {
	if exported {
		return VisibilityPublic
	}
	return VisibilityPrivate
}

// tsMemberVisibility inspects a class member (method_definition,
// public_field_definition) for an accessibility modifier child. The TS
// grammar exposes the modifier as an `accessibility_modifier` node
// containing the keyword text.
func tsMemberVisibility(member *sitter.Node, src []byte) string {
	if member == nil {
		return VisibilityPublic
	}
	for i := 0; i < int(member.ChildCount()); i++ {
		c := member.Child(i)
		if c == nil || c.Type() != "accessibility_modifier" {
			continue
		}
		switch c.Content(src) {
		case "private":
			return VisibilityPrivate
		case "protected":
			return VisibilityProtected
		case "public":
			return VisibilityPublic
		}
	}
	return VisibilityPublic
}

func extractTSMethodReturnType(methodNode *sitter.Node, src []byte) string {
	for i := 0; i < int(methodNode.NamedChildCount()); i++ {
		child := methodNode.NamedChild(i)
		if child.Type() == "type_annotation" {
			if child.NamedChildCount() > 0 {
				typeNode := child.NamedChild(0)
				return normalizeTypeName(typeNode.Content(src))
			}
		}
	}
	return ""
}

func inferTypeFromNewExpr(node *sitter.Node, src []byte) string {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		child := node.NamedChild(i)
		if child.Type() == "identifier" || child.Type() == "type_identifier" {
			name := child.Content(src)
			if len(name) > 0 && name[0] >= 'A' && name[0] <= 'Z' {
				return name
			}
		}
	}
	return ""
}

// tsTypeParams reads the `type_parameters` child of a TS declaration
// (function_declaration / class_declaration / interface_declaration /
// type_alias_declaration) and returns each declared type parameter
// as {name, bound, default} where bound and default are optional.
//
// TS grammar: type_parameters wraps `type_parameter` children. Each
// type_parameter has `name` (type_identifier), an optional
// `constraint` (extends X) and an optional `default_type`.
func tsTypeParams(decl *sitter.Node, src []byte) []map[string]string {
	if decl == nil {
		return nil
	}
	tps := decl.ChildByFieldName("type_parameters")
	if tps == nil {
		return nil
	}
	var out []map[string]string
	for i := 0; i < int(tps.NamedChildCount()); i++ {
		tp := tps.NamedChild(i)
		if tp == nil || tp.Type() != "type_parameter" {
			continue
		}
		entry := map[string]string{}
		if n := tp.ChildByFieldName("name"); n != nil {
			entry["name"] = n.Content(src)
		}
		// constraint child is the `extends X` part.
		for j := 0; j < int(tp.ChildCount()); j++ {
			c := tp.Child(j)
			if c == nil {
				continue
			}
			switch c.Type() {
			case "constraint":
				// Walk inner type — strip the leading "extends".
				txt := strings.TrimSpace(c.Content(src))
				txt = strings.TrimPrefix(txt, "extends")
				entry["bound"] = strings.TrimSpace(txt)
			case "default_type":
				txt := strings.TrimSpace(c.Content(src))
				txt = strings.TrimPrefix(txt, "=")
				entry["default"] = strings.TrimSpace(txt)
			}
		}
		if entry["name"] != "" {
			out = append(out, entry)
		}
	}
	return out
}

// isExternalTSImport returns true when the import path looks like a
// node module ("react", "@nestjs/common", "lodash/get") rather than a
// relative-path source import ("./foo", "../bar").
func isExternalTSImport(path string) bool {
	if path == "" {
		return false
	}
	if strings.HasPrefix(path, ".") || strings.HasPrefix(path, "/") {
		return false
	}
	return true
}

// tsImportDisplayName picks a short name for an import node — the
// trailing path segment for relative imports, or the module name (or
// scoped/module pair) for node modules.
func tsImportDisplayName(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		// Keep scoped @x/y → "@x/y", "@x/y/z" → "y/z" feels odd, but
		// we want a stable handle. Use the bare last segment when the
		// path has no '@' prefix; for scoped packages keep both
		// segments to disambiguate.
		if strings.HasPrefix(path, "@") {
			return path
		}
		return path[i+1:]
	}
	return path
}
