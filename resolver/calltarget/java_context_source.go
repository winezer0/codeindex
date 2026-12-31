package calltarget

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/javacontext"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// javaContextSource adapts scoped declaration facts, never source text, to type projection.
type javaContextSource struct {
	ctx      *ResolverContext
	anchor   *basetypes.Node
	bindings map[basetypes.LexicalPosition]javaContextParameter
	active   map[basetypes.LexicalPosition]bool
}

type javaContextParameter struct {
	context      basetypes.JavaLambdaContext
	index, count int
}

// javaContextStrings reads both in-memory and JSON-restored string lists.
func javaContextStrings(value any) []string {
	if result, ok := value.([]string); ok {
		return result
	}
	values, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, len(values))
	for i, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil
		}
		result[i] = text
	}
	return result
}

// Declared qualifies names against the actual declaration file and graph scope.
func (s *javaContextSource) Declared(raw string, variables []string) (javacontext.Type, bool) {
	typ, ok := s.declaredAt(raw, s.anchor, variables)
	bindings := make(map[string]javacontext.Type, len(variables))
	for _, name := range variables {
		bindings[name] = javacontext.Type{Name: javacontext.Wildcard}
	}
	return javacontext.Substitute(typ, bindings), ok
}

// declaredAt keeps signature variables symbolic while qualifying every concrete nested argument.
func (s *javaContextSource) declaredAt(raw string, anchor *basetypes.Node, variables []string) (javacontext.Type, bool) {
	typ, ok := javacontext.Parse(raw)
	if !ok {
		return javacontext.Type{}, false
	}
	return s.qualify(typ, anchor, variables)
}

// qualify requires exact source/import/prelude identity and preserves unknown wildcard arguments.
func (s *javaContextSource) qualify(typ javacontext.Type, anchor *basetypes.Node, variables []string) (javacontext.Type, bool) {
	if anchor == nil {
		return javacontext.Type{}, false
	}
	if typ.Name != javacontext.Wildcard && !slices.Contains(variables, typ.Name) {
		name, ok := s.qualifiedName(typ.Name, anchor)
		if !ok {
			return javacontext.Type{}, false
		}
		typ.Name = name
	}
	args := make([]javacontext.Type, len(typ.Arguments))
	for i, arg := range typ.Arguments {
		value, ok := s.qualify(arg, anchor, variables)
		if !ok {
			return javacontext.Type{}, false
		}
		args[i] = value
	}
	typ.Arguments = args
	return typ, true
}

// qualifiedName applies explicit imports and source identity before the java.lang prelude.
func (s *javaContextSource) qualifiedName(name string, anchor *basetypes.Node) (string, bool) {
	if strings.Contains(name, ".") {
		return name, true
	}
	switch name {
	case "void", "boolean", "byte", "short", "int", "long", "float", "double", "char":
		return name, true
	}
	key := importBindingFileKey{scopeID: anchor.ScopeID, filePath: canonicalGraphPath(anchor.FilePath)}
	if imported, ok := s.ctx.importAliasesByFile[key][name]; ok {
		return strings.ReplaceAll(imported.importPath, "/", "."), true
	}
	full := name
	if anchor.PkgName != "" {
		full = anchor.PkgName + "." + name
	}
	if node, ambiguous := s.sourceType(full); node != nil || ambiguous {
		return full, !ambiguous
	}
	if _, ok := stdlib.LookupGlobal(basetypes.LanguageJava, "java.lang", name); ok {
		return "java.lang." + name, true
	}
	if _, ok := stdlib.LookupType(basetypes.LanguageJava, "java.lang", name); ok {
		return "java.lang." + name, true
	}
	return "", false
}

// sourceType requires a unique exact type within all graph isolation dimensions.
func (s *javaContextSource) sourceType(name string) (*basetypes.Node, bool) {
	short := name[strings.LastIndex(name, ".")+1:]
	var found *basetypes.Node
	for _, node := range s.ctx.nodesByName[short] {
		if node == nil || node.FilePath == "" || node.Kind != basetypes.KindType && node.Kind != basetypes.KindInterface || !javaSameGraphScope(s.anchor, node) {
			continue
		}
		qualified := node.Name
		if node.PkgName != "" {
			qualified = node.PkgName + "." + node.Name
		}
		if qualified != name {
			continue
		}
		if found != nil {
			return nil, true
		}
		found = node
	}
	return found, false
}

// Binding projects only the exact lambda parameter declaration and prevents contextual cycles.
func (s *javaContextSource) Binding(at basetypes.LexicalPosition) (javacontext.Type, bool) {
	parameter, ok := s.bindings[at]
	if !ok || s.active[at] || len(s.active) >= basetypes.JavaTypeContextMaxDepth {
		return javacontext.Type{}, false
	}
	s.active[at] = true
	defer delete(s.active, at)
	params, ok := (javacontext.Projection{Source: s}).LambdaParameters(parameter.context, len(s.active))
	if !ok || len(params) != parameter.count || parameter.index >= len(params) {
		return javacontext.Type{}, false
	}
	return params[parameter.index], true
}

// Method selects one exact member signature; same-arity overloads remain ambiguous.
func (s *javaContextSource) Method(receiver javacontext.Type, name string, arity int) (javacontext.Signature, bool) {
	owner, ambiguous := s.sourceType(receiver.Name)
	if ambiguous {
		return javacontext.Signature{}, false
	}
	if owner != nil {
		var selected *basetypes.Node
		for _, node := range s.ctx.nodesByName[name] {
			if node == nil || node.Kind != basetypes.KindMethod || !javaReturnChainMethodMember(s.ctx, node, owner) || node.ArgCount == nil || !node.ArgCount.Contains(arity) {
				continue
			}
			if selected != nil {
				return javacontext.Signature{}, false
			}
			selected = node
		}
		if selected == nil || callablePolicyDecision(s.ctx, &basetypes.Edge{From: s.anchor.ID, Kind: basetypes.EdgeCalls}, selected, basetypes.LanguageJava).Compatibility != callablepolicy.Compatible {
			return javacontext.Signature{}, false
		}
		return s.sourceSignature(owner, selected)
	}
	pkg, typ := javaContextTypeParts(receiver.Name)
	method, ok := stdlib.LookupReceiverMethod(basetypes.LanguageJava, pkg, typ, name)
	if !ok || method.ArgCount == nil || !method.ArgCount.Contains(arity) {
		return javacontext.Signature{}, false
	}
	return s.catalogSignature(receiver.Name, method)
}

// Field projects a visible declared field through the same generic signature authority as methods.
func (s *javaContextSource) Field(receiver javacontext.Type, name string) (javacontext.Signature, bool) {
	owner, ambiguous := s.sourceType(receiver.Name)
	if owner == nil || ambiguous {
		return javacontext.Signature{}, false
	}
	field := javaReturnChainMember(s.ctx, s.anchor, owner, name)
	if field == nil {
		return javacontext.Signature{}, false
	}
	raw, _ := field.Meta[basetypes.MetaFieldType].(string)
	if raw == "" {
		return javacontext.Signature{}, false
	}
	sig := javacontext.Signature{TypeParameters: javaContextStrings(owner.Meta[basetypes.MetaTypeParams])}
	return s.signatureTypes(sig, field, nil, raw)
}

// Functional accepts one abstract member and rejects unprojected inheritance.
func (s *javaContextSource) Functional(receiver javacontext.Type) (javacontext.Signature, bool) {
	owner, ambiguous := s.sourceType(receiver.Name)
	if ambiguous {
		return javacontext.Signature{}, false
	}
	if owner != nil {
		if owner.Kind != basetypes.KindInterface || owner.Meta[basetypes.MetaJavaTypeHierarchyOpen] == true {
			return javacontext.Signature{}, false
		}
		var selected *basetypes.Node
		for _, edge := range s.ctx.inEdgesByNode[owner.ID] {
			node := s.ctx.nodeByID[edge.From]
			if edge.Kind != basetypes.EdgeMemberOf || node == nil || node.Kind != basetypes.KindMethod || node.Meta[basetypes.MetaIsAbstract] != true {
				continue
			}
			if selected != nil {
				return javacontext.Signature{}, false
			}
			selected = node
		}
		return s.sourceSignature(owner, selected)
	}
	pkg, name := javaContextTypeParts(receiver.Name)
	typ, ok := stdlib.LookupType(basetypes.LanguageJava, pkg, name)
	if !ok || typ.FunctionalMethod == "" {
		return javacontext.Signature{}, false
	}
	method, ok := stdlib.LookupReceiverMethod(basetypes.LanguageJava, pkg, name, typ.FunctionalMethod)
	if !ok {
		return javacontext.Signature{}, false
	}
	return s.catalogSignature(receiver.Name, method)
}

// sourceSignature qualifies raw signature types at their declaring file, not at the caller.
func (s *javaContextSource) sourceSignature(owner, method *basetypes.Node) (javacontext.Signature, bool) {
	if method == nil {
		return javacontext.Signature{}, false
	}
	sig := javacontext.Signature{TypeParameters: javaContextStrings(owner.Meta[basetypes.MetaTypeParams]), MethodParameters: javaContextStrings(method.Meta[basetypes.MetaTypeParams])}
	raw, exists := method.Meta[basetypes.MetaParamTypes]
	if !exists {
		return javacontext.Signature{}, false
	}
	params := javaContextStrings(raw)
	if method.ArgCount == nil || !method.ArgCount.Contains(len(params)) || (params == nil && !javaContextEmptyStrings(raw)) {
		return javacontext.Signature{}, false
	}
	result, _ := method.Meta[basetypes.MetaReturnType].(string)
	return s.signatureTypes(sig, method, params, result)
}

// catalogSignature reads the same catalog used by normal target resolution.
func (s *javaContextSource) catalogSignature(receiver string, method stdlib.Method) (javacontext.Signature, bool) {
	pkg, name := javaContextTypeParts(receiver)
	owner, ok := stdlib.LookupType(basetypes.LanguageJava, pkg, name)
	if !ok {
		return javacontext.Signature{}, false
	}
	anchor := *s.anchor
	anchor.PkgName = pkg
	anchor.FilePath = ""
	result := ""
	if len(method.ReturnTypes) == 1 {
		result = method.ReturnTypes[0]
	}
	sig := javacontext.Signature{TypeParameters: owner.TypeParameters, MethodParameters: method.TypeParameters}
	return s.signatureTypes(sig, &anchor, method.ParamTypes, result)
}

// signatureTypes preserves unresolved declared variables for bounded substitution.
func (s *javaContextSource) signatureTypes(sig javacontext.Signature, anchor *basetypes.Node, params []string, result string) (javacontext.Signature, bool) {
	variables := append(slices.Clone(sig.TypeParameters), sig.MethodParameters...)
	for _, raw := range params {
		typ, ok := s.declaredAt(raw, anchor, variables)
		if !ok {
			return javacontext.Signature{}, false
		}
		sig.Parameters = append(sig.Parameters, typ)
	}
	if result != "" {
		typ, ok := s.declaredAt(result, anchor, variables)
		if !ok {
			return javacontext.Signature{}, false
		}
		sig.Result = typ
	}
	return sig, true
}

// javaContextTypeParts splits an already qualified outer type identity.
func javaContextTypeParts(name string) (string, string) {
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return "", name
	}
	return name[:i], name[i+1:]
}

// javaContextParameters indexes exact parameter positions only for the invoking source file.
func javaContextParameters(ctx *ResolverContext, anchor *basetypes.Node) map[basetypes.LexicalPosition]javaContextParameter {
	result := make(map[basetypes.LexicalPosition]javaContextParameter)
	for _, closure := range ctx.nodeByID {
		if closure.Kind != basetypes.KindClosure || closure.FilePath != anchor.FilePath || !javaSameGraphScope(anchor, closure) {
			continue
		}
		raw, _ := closure.Meta[basetypes.MetaJavaLambdaContext].(string)
		var context basetypes.JavaLambdaContext
		if raw == "" || json.Unmarshal([]byte(raw), &context) != nil {
			continue
		}
		var parameters []*basetypes.Node
		for _, edge := range ctx.inEdgesByNode[closure.ID] {
			node := ctx.nodeByID[edge.From]
			if edge.Kind == basetypes.EdgeParamOf && node != nil && node.Kind == basetypes.KindParam {
				parameters = append(parameters, node)
			}
		}
		slices.SortFunc(parameters, func(a, b *basetypes.Node) int {
			if a.StartLine != b.StartLine {
				return a.StartLine - b.StartLine
			}
			return a.StartCol - b.StartCol
		})
		for i, node := range parameters {
			result[basetypes.LexicalPosition{Line: node.StartLine, Column: node.StartCol}] = javaContextParameter{context: context, index: i, count: len(parameters)}
		}
	}
	return result
}

// javaContextEmptyStrings distinguishes a valid empty signature from malformed restored facts.
func javaContextEmptyStrings(value any) bool {
	switch values := value.(type) {
	case []string:
		return len(values) == 0
	case []any:
		return len(values) == 0
	default:
		return false
	}
}
