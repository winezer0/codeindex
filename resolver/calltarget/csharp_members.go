package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/parser/basetypes"
)

// csharpDirectOwner follows an explicit declaration edge, never a same-spelled type.
func csharpDirectOwner(ctx *ResolverContext, node *basetypes.Node) *basetypes.Node {
	if ctx == nil || node == nil {
		return nil
	}
	var owner *basetypes.Node
	edges := ctx.outEdgesByNode[node.ID]
	if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
		edges = ctx.inEdgesByNode[node.ID]
	}
	for _, edge := range edges {
		candidate := ctx.nodeByID[edge.To]
		valid := edge.Kind == basetypes.EdgeMemberOf
		if node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface {
			candidate, valid = ctx.nodeByID[edge.From], edge.Kind == basetypes.EdgeDefines
		}
		if !valid || candidate == nil || candidate.ScopeID != node.ScopeID || (candidate.Kind != basetypes.KindType && candidate.Kind != basetypes.KindInterface) {
			continue
		}
		if owner != nil && owner.ID != candidate.ID {
			return nil
		}
		owner = candidate
	}
	return owner
}

// csharpEnclosingPrivateOwner proves nested access to an enclosing partial declaration.
func csharpEnclosingPrivateOwner(ctx *ResolverContext, caller, target *basetypes.Node) bool {
	if caller == nil || target == nil || caller.ScopeID == "" || caller.ScopeID != target.ScopeID {
		return false
	}
	seen := make(map[string]bool)
	for owner := csharpDirectOwner(ctx, caller); owner != nil && !seen[owner.ID]; owner = csharpDirectOwner(ctx, owner) {
		seen[owner.ID] = true
		if owner.ID == target.ID {
			return true
		}
		if csharpSamePartialType(owner, target) {
			return true
		}
	}
	return false
}

// csharpSamePartialType admits only explicit nongeneric top-level partial declarations.
func csharpSamePartialType(first, second *basetypes.Node) bool {
	return csharpNodeFlag(first, basetypes.MetaCSharpPartialType) && csharpNodeFlag(second, basetypes.MetaCSharpPartialType) && first.ScopeID != "" && first.ScopeID == second.ScopeID && first.ProjectID == second.ProjectID && first.UnitID != "" && first.UnitID == second.UnitID && first.PkgName == second.PkgName && first.Name == second.Name && first.QualName != "" && first.QualName == second.QualName
}

// csharpNodeFlag reads a declaration boolean without coercing unknown metadata.
func csharpNodeFlag(node *basetypes.Node, key string) bool {
	if node == nil {
		return false
	}
	value, _ := node.Meta[key].(bool)
	return value
}

// csharpReducedExtension distinguishes instance syntax from an ordinary static invocation.
func csharpReducedExtension(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if edge == nil || candidate == nil || candidate.Language != basetypes.LanguageCSharp || edgeLanguage(edge) != basetypes.LanguageCSharp {
		return false
	}
	receiver, _ := candidate.Meta[basetypes.MetaCSharpExtensionReceiver].(string)
	if receiver == "" {
		return false
	}
	selected, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	target := basetypes.ToNodeFromID(edge.To)
	if selected == "" || selected == target.Name || target.TypeName == "" || target.TypeName == "*" || target.TypeName == candidate.TypeName {
		return false
	}
	if ctx != nil && ctx.lexical != nil {
		binding := lexicalLookup(ctx, edge, target.Name)
		if binding.State == basetypes.LexicalBound && (binding.Binding.Kind == basetypes.LexicalType || binding.Binding.Kind == basetypes.LexicalImport) {
			return false
		}
	}
	return true
}

// csharpCandidateArity admits reduced syntax without discarding a possible static invocation.
func csharpCandidateArity(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (basetypes.ArityRange, bool) {
	value, known := declarationArity(ctx, node)
	if known && csharpReducedExtension(ctx, edge, node) && value.Min > 0 {
		value.Min--
		if csharpExtensionReceiverProven(ctx, edge) && value.Max != nil && *value.Max > 0 {
			maximum := *value.Max - 1
			value.Max = &maximum
		}
	}
	return value, known
}

// csharpCandidateTypes aligns proven reduced calls and avoids guessing ambiguous invocation forms.
func csharpCandidateTypes(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node, types []string) []string {
	if csharpReducedExtension(ctx, edge, node) && len(types) > 0 {
		if !csharpExtensionReceiverProven(ctx, edge) {
			return nil
		}
		return types[1:]
	}
	return types
}

// csharpExtensionReceiverProven requires a selected value slot rather than a type or alias.
func csharpExtensionReceiverProven(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if ctx == nil || ctx.lexical == nil {
		return false
	}
	selected := lexicalLookup(ctx, edge, basetypes.ToNodeFromID(edge.To).Name)
	if selected.State != basetypes.LexicalBound {
		return false
	}
	switch selected.Binding.Kind {
	case basetypes.LexicalVariable, basetypes.LexicalParameter, basetypes.LexicalField:
		return true
	default:
		return false
	}
}

// csharpExtensionReceiverCompatible rejects a proven incompatible receiver without guessing missing types.
func csharpExtensionReceiverCompatible(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) bool {
	if !csharpReducedExtension(ctx, edge, node) {
		return true
	}
	want, _ := node.Meta[basetypes.MetaCSharpExtensionReceiver].(string)
	got, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	return argumentcompat.Evaluate([]string{strings.TrimSuffix(want, "?")}, []string{strings.TrimSuffix(got, "?")}) != basetypes.EvidenceConflict
}
