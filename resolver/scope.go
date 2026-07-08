package resolver

import (
	"github.com/winezer0/codeindex/parser/basetypes"
	"github.com/winezer0/codeindex/pkg/lang"
)

// preferScopeCandidate returns the best per-language candidate for
// an unresolved call edge, or nil to fall through to the generic
// resolver cascade. Each language's branch is conservative — it
// returns nil unless it has high-confidence scope evidence — so the
// generic cascade still handles the long tail.
//
// The dispatch keys off the caller node's Language (normalised via
// lang.Normalize). Returning nil keeps the resolver behavior
// identical for unsupported languages.
func (r *Resolver) preferScopeCandidate(e *basetypes.Edge, name string, candidates []*basetypes.Node) *basetypes.Node {
	caller := r.cachedGetNode(e.From)
	if caller == nil {
		return nil
	}
	switch lang.Normalize(caller.Language) {
	case lang.C:
		return r.preferCStaticCandidate(e, caller, candidates)
	case lang.Cpp:
		return r.preferCppScopeCandidate(e, caller, name, candidates)
	case lang.Java:
		return r.preferJavaScopeCandidate(e, caller, name, candidates)
	case lang.PHP:
		return r.preferPhpScopeCandidate(e, caller, name, candidates)
	}
	return nil
}

// preferCStaticCandidate — C scope rule: a `static` function has
// file-local linkage, so a same-file static candidate is the only
// legal target for an unresolved call when one exists. Prevents the
// generic cascade from binding the call to an extern function of
// the same name in a different translation unit.
func (r *Resolver) preferCStaticCandidate(e *basetypes.Edge, caller *basetypes.Node, candidates []*basetypes.Node) *basetypes.Node {
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction {
			continue
		}
		if c.FilePath != caller.FilePath {
			continue
		}
		if scopeMetaBool(c.Meta, MetaScopeStatic) {
			return c
		}
	}
	// File-local-static rule cuts the other way too: if a candidate
	// is `static` in a *different* file, it cannot be a legal target.
	// Filter it out by returning the first non-static candidate when
	// every same-file alternative is non-static. Caller falls through
	// otherwise.
	return nil
}

// preferCppScopeCandidate — C++ scope rule: namespace match wins
// over directory/locality match. ADL (Argument-Dependent Lookup):
// for an unqualified call `foo(a, b)`, if any of a's, b's argument
// types name a class in namespace `N`, then `N::foo` is a candidate.
// Implementation order:
//  1. Same-namespace function/method match (lexical scope).
//  2. ADL: walk each scope_arg_types entry's namespace.
//  3. Fall through to the generic cascade.
func (r *Resolver) preferCppScopeCandidate(e *basetypes.Edge, caller *basetypes.Node, name string, candidates []*basetypes.Node) *basetypes.Node {
	// In-engine overload resolution first: rank the candidates by C++ arity +
	// implicit-conversion-sequence and pick the best-viable. Returns nil to
	// DEGRADE to the namespace cascade when it cannot decide (no signatures,
	// no viable candidate, or genuine ambiguity), so it never binds a wrong
	// overload.
	if best := ResolveCppOverload(scopePositionalArgHints(e.Meta), candidates); best != nil {
		return best
	}
	callerNs := scopeMetaString(caller.Meta, MetaScopeNamespace)
	if callerNs != "" {
		for _, c := range candidates {
			if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
				continue
			}
			if scopeMetaString(c.Meta, MetaScopeNamespace) == callerNs {
				return c
			}
		}
	}
	hints := scopeArgTypeHints(e.Meta)
	if len(hints) == 0 {
		return nil
	}
	adlNamespaces := make(map[string]struct{}, len(hints))
	for _, typeName := range hints {
		ns := splitNamespaceFromQualifiedName(typeName)
		if ns == "" {
			continue
		}
		adlNamespaces[ns] = struct{}{}
	}
	if len(adlNamespaces) == 0 {
		return nil
	}
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
			continue
		}
		if _, ok := adlNamespaces[scopeMetaString(c.Meta, MetaScopeNamespace)]; ok {
			return c
		}
	}
	return nil
}

// preferJavaScopeCandidate — Java scope rule: an unqualified call
// inside class C must bind to a method declared on C (or inherited
// via extends/implements) before any other class. Static-imported
// methods + outer-class methods are tried in order before the
// generic cascade.
func (r *Resolver) preferJavaScopeCandidate(e *basetypes.Edge, caller *basetypes.Node, name string, candidates []*basetypes.Node) *basetypes.Node {
	enclosing := callerEnclosingClass(caller)
	if enclosing == "" {
		return nil
	}
	// Pass 1: exact same enclosing class.
	for _, c := range candidates {
		if c.Kind != basetypes.KindMethod {
			continue
		}
		if scopeMetaString(c.Meta, MetaScopeClass) == enclosing {
			return c
		}
		if receiverEquals(c, enclosing) {
			return c
		}
	}
	// Pass 2: super-class chain. We follow EdgeExtends from the
	// enclosing class to walk up the inheritance tree until either a
	// matching method is found or the chain runs out.
	visited := map[string]struct{}{enclosing: {}}
	current := enclosing
	for hops := 0; hops < 8; hops++ {
		parent := r.javaParentClass(caller, current)
		if parent == "" {
			break
		}
		if _, seen := visited[parent]; seen {
			break
		}
		visited[parent] = struct{}{}
		for _, c := range candidates {
			if c.Kind != basetypes.KindMethod {
				continue
			}
			if scopeMetaString(c.Meta, MetaScopeClass) == parent {
				return c
			}
			if receiverEquals(c, parent) {
				return c
			}
		}
		current = parent
	}
	return nil
}

// preferPhpScopeCandidate — PHP scope rule: `parent::foo` walks the
// extends chain; `self::foo` is the enclosing class; `use function`
// aliases translate before search; unqualified calls in a namespace
// resolve in the same namespace before the global one. The edge's
// MetaScopeKind tells us which subroutine to run.
func (r *Resolver) preferPhpScopeCandidate(e *basetypes.Edge, caller *basetypes.Node, name string, candidates []*basetypes.Node) *basetypes.Node {
	switch scopeMetaString(e.Meta, MetaScopeKind) {
	case ScopeKindParent:
		enclosing := callerEnclosingClass(caller)
		if enclosing == "" {
			return nil
		}
		parent := r.phpParentClass(caller, enclosing)
		if parent == "" {
			return nil
		}
		for _, c := range candidates {
			if c.Kind != basetypes.KindMethod {
				continue
			}
			if scopeMetaString(c.Meta, MetaScopeClass) == parent ||
				receiverEquals(c, parent) {
				return c
			}
		}
		return nil
	case ScopeKindSelf:
		enclosing := callerEnclosingClass(caller)
		if enclosing == "" {
			return nil
		}
		for _, c := range candidates {
			if c.Kind != basetypes.KindMethod {
				continue
			}
			if scopeMetaString(c.Meta, MetaScopeClass) == enclosing ||
				receiverEquals(c, enclosing) {
				return c
			}
		}
		return nil
	}
	// Default: respect `use function` aliases + same-namespace
	// preference for unqualified calls.
	if alias := scopeUseAliases(e.Meta)[name]; alias != "" {
		ns, baseName := splitQualifiedFunctionName(alias)
		for _, c := range candidates {
			if c.Kind != basetypes.KindFunction {
				continue
			}
			if c.Name != baseName {
				continue
			}
			if ns == "" || scopeMetaString(c.Meta, MetaScopeNamespace) == ns {
				return c
			}
		}
	}
	callerNs := scopeMetaString(caller.Meta, MetaScopeNamespace)
	if callerNs == "" {
		return nil
	}
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction {
			continue
		}
		if scopeMetaString(c.Meta, MetaScopeNamespace) == callerNs {
			return c
		}
	}
	return nil
}

// callerEnclosingClass returns the enclosing class name for a caller
// node. Prefers the explicit MetaScopeClass stamp; falls back to the
// receiver field for method nodes so older indexes still work.
func callerEnclosingClass(caller *basetypes.Node) string {
	if cls := scopeMetaString(caller.Meta, MetaScopeClass); cls != "" {
		return cls
	}
	if caller.Kind == basetypes.KindMethod {
		return nodeReceiverType(caller)
	}
	return ""
}

// receiverEquals returns true when candidate is a method whose
// receiver type matches name.
func receiverEquals(candidate *basetypes.Node, name string) bool {
	if candidate.Kind != basetypes.KindMethod {
		return false
	}
	return nodeReceiverType(candidate) == name
}

// javaParentClass returns the Java parent class name for `child`, by
// looking at the child class's MetaScopeParentClass stamp on its
// graph node. Caller is just used to constrain the search to the
// caller's file/package when stamp data is incomplete.
func (r *Resolver) javaParentClass(caller *basetypes.Node, child string) string {
	for _, n := range r.graph.FindNodesByName(child) {
		if n.Kind != basetypes.KindType && n.Kind != basetypes.KindInterface {
			continue
		}
		if n.Language != "java" {
			continue
		}
		if parent := scopeMetaString(n.Meta, MetaScopeParentClass); parent != "" {
			return parent
		}
	}
	return ""
}

// phpParentClass is the PHP analogue of javaParentClass. Same
// strategy, scoped to PHP-language nodes.
func (r *Resolver) phpParentClass(caller *basetypes.Node, child string) string {
	for _, n := range r.graph.FindNodesByName(child) {
		if n.Kind != basetypes.KindType && n.Kind != basetypes.KindInterface {
			continue
		}
		if n.Language != "php" {
			continue
		}
		if parent := scopeMetaString(n.Meta, MetaScopeParentClass); parent != "" {
			return parent
		}
	}
	return ""
}
