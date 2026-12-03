package calltarget

import (
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// phpCanonicalName adapts case-insensitive function and type names at the language boundary.
func phpCanonicalName(name string) string { return strings.ToLower(strings.Trim(name, "\\")) }

// indexPHPNodeNames adds language-canonical aliases without changing source spelling or identity.
func (ctx *ResolverContext) indexPHPNodeNames(node *basetypes.Node, purpose resolverContextPurpose) {
	if node.Language != basetypes.LanguagePHP || node.Name == "" {
		return
	}
	if node.Kind != basetypes.KindFunction && node.Kind != basetypes.KindMethod && node.Kind != basetypes.KindType && node.Kind != basetypes.KindInterface {
		return
	}
	seen := map[string]bool{node.Name: true}
	for _, alias := range []string{phpCanonicalName(node.Name), phpCanonicalName(node.QualName)} {
		if alias == "" || seen[alias] {
			continue
		}
		seen[alias] = true
		ctx.nodesByName[alias] = append(ctx.nodesByName[alias], node)
		if purpose == resolverContextFull && node.UnitID != "" {
			key := node.UnitID + "\x00" + alias
			ctx.nodesByUnitAndName[key] = append(ctx.nodesByUnitAndName[key], node)
		}
	}
}

// phpFunctionName preserves namespaces rather than collapsing source names to a basename.
func phpFunctionName(node *basetypes.Node) string {
	if node.QualName != "" {
		return phpCanonicalName(node.QualName)
	}
	namespace, _ := node.Meta[basetypes.MetaNamespace].(string)
	if namespace != "" {
		return phpCanonicalName(namespace + "\\" + node.Name)
	}
	return phpCanonicalName(node.Name)
}

// indexPHPFunctions builds a derived candidate index without inventing lexical bindings.
func (ctx *ResolverContext) indexPHPFunctions() {
	ctx.lexical.phpFunctions = make(map[string][]*basetypes.Node)
	for _, node := range ctx.nodeByID {
		if node.Language != basetypes.LanguagePHP || node.Kind != basetypes.KindFunction || node.FilePath == "" || isSyntheticNode(node) {
			continue
		}
		key := node.ScopeID + "\x00" + phpFunctionName(node)
		ctx.lexical.phpFunctions[key] = append(ctx.lexical.phpFunctions[key], node)
	}
	for _, nodes := range ctx.lexical.phpFunctions {
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	}
}

// phpFunctionFact confirms a source candidate using its independently persisted declaration.
func phpFunctionFact(ctx *ResolverContext, node *basetypes.Node) bool {
	identity, _ := node.Meta[basetypes.MetaLexicalDeclaration].(string)
	var at basetypes.LexicalPosition
	if count, err := fmt.Sscanf(identity, "%d:%d", &at.Line, &at.Column); err != nil || count != 2 {
		return false
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: node.ScopeID, filePath: canonicalGraphPath(node.FilePath)}]
	selected := index.LookupNamespace(strings.ToLower(node.Name), basetypes.LexicalNamespaceFunction, at)
	return selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalFunction && containsDeclaration(node, []basetypes.LexicalPosition{selected.Binding.Declaration})
}

// phpSourceFunctions applies PHP namespace priority before global function fallback.
func phpSourceFunctions(ctx *ResolverContext, edge *basetypes.Edge, name string) []*basetypes.Node {
	if ctx == nil || ctx.lexical == nil {
		return nil
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return nil
	}
	selected := lexicalLookup(ctx, edge, name)
	canonical := phpCanonicalName(name)
	if selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalImport {
		return ctx.lexical.phpFunctions[caller.ScopeID+"\x00"+phpCanonicalName(selected.Binding.TypeName)]
	}
	if qualified, _ := edge.Meta[basetypes.MetaLookupQualifiedName].(string); qualified != "" {
		return ctx.lexical.phpFunctions[caller.ScopeID+"\x00"+phpCanonicalName(qualified)]
	}
	namespace, _ := edge.Meta[basetypes.MetaNamespace].(string)
	if namespace != "" {
		if candidates := ctx.lexical.phpFunctions[caller.ScopeID+"\x00"+phpCanonicalName(namespace+"\\"+canonical)]; len(candidates) > 0 {
			return candidates
		}
	}
	return ctx.lexical.phpFunctions[caller.ScopeID+"\x00"+canonical]
}

// resolvePHPSourceFunction selects only proven source functions, preserving include-unit evidence.
func resolvePHPSourceFunction(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if edgeLanguage(edge) != basetypes.LanguagePHP || edge.Meta[basetypes.MetaLexicalNamespace] != basetypes.LexicalNamespaceFunction {
		return false
	}
	if selected := lexicalLookup(ctx, edge, name); selected.State == basetypes.LexicalUnknown || selected.State == basetypes.LexicalUninitialized {
		return false
	}
	candidates := phpSourceFunctions(ctx, edge, name)
	if len(candidates) == 0 {
		return false
	}
	candidates = filterCallCandidates(ctx, edge, candidates, basetypes.LanguagePHP)
	allowed := make(map[string]bool, len(candidates))
	for _, node := range candidates {
		allowed[node.ID] = true
	}
	if len(candidates) > 1 {
		result := callresolution.ResolveName(callresolution.NameRequest{Target: name, Caller: ctx.nodeByID[edge.From], Index: nameResolutionIndex{ResolverContext: ctx}, Filter: func(nodes []*basetypes.Node, _ callresolution.NameMatch) []*basetypes.Node {
			var matches []*basetypes.Node
			for _, node := range nodes {
				if allowed[node.ID] {
					matches = append(matches, node)
				}
			}
			return matches
		}})
		if result.Candidate != nil {
			candidates = []*basetypes.Node{result.Candidate}
		}
	}
	if len(candidates) == 1 && phpFunctionFact(ctx, candidates[0]) {
		applyResolvedDecision(ctx, edge, candidates[0], basetypes.EvidenceLexicalScope, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget)
		return true
	}
	var uncertain []resolution.Candidate
	for _, node := range candidates {
		uncertain = append(uncertain, resolution.Candidate{Node: node})
	}
	decision := resolution.BoundedCandidateDecision(uncertain, basetypes.DefaultPersistedCandidateLimit, basetypes.EvidenceLexicalScope, basetypes.OriginASTInferred, basetypes.ResolverReasonUnresolvedTarget)
	if basetypes.IsResolvedTarget(edge.To) {
		target := basetypes.ToNodeFromID(edge.To)
		target.IsResolved, target.ID, target.SystemLayer = false, "", basetypes.SystemLayerNone
		queueResolverRetarget(ctx, edge, target.ToNodeID())
	}
	decision.Apply(edge)
	return true
}
