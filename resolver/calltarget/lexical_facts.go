package calltarget

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

type lexicalPackageKey struct{ scopeID, directory, packageName, language string }

type lexicalPackage struct {
	incomplete   bool
	bindings     map[string]basetypes.LexicalBindingFact
	declarations map[string]map[string][]basetypes.LexicalPosition
}

type lexicalContext struct {
	files                  map[importBindingFileKey]*lexical.Index
	packages               map[lexicalPackageKey]*lexicalPackage
	csharpGlobalBoundaries map[string]bool
	phpFunctions           map[string][]*basetypes.Node
}

// buildLexicalFacts loads file snapshots once per resolver session and analysis scope.
func (ctx *ResolverContext) buildLexicalFacts() error {
	ctx.lexical = &lexicalContext{files: make(map[importBindingFileKey]*lexical.Index), packages: make(map[lexicalPackageKey]*lexicalPackage), csharpGlobalBoundaries: make(map[string]bool)}
	ids := make([]string, 0, len(ctx.nodeByID))
	for id := range ctx.nodeByID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := ctx.nodeByID[id]
		if node.Kind != basetypes.KindFile || !supportsLexicalLanguage(node.Language) {
			continue
		}
		if node.Language == basetypes.LanguageCSharp && node.Meta[basetypes.MetaGlobalLexicalBoundary] == true {
			ctx.lexical.csharpGlobalBoundaries[node.ScopeID] = true
		}
		index, err := lexical.Decode(node)
		if err != nil {
			return err
		}
		ctx.lexical.files[importBindingFileKey{scopeID: node.ScopeID, filePath: canonicalGraphPath(node.FilePath)}] = index
		ctx.addLexicalPackageFile(node, index)
	}
	ctx.indexPHPFunctions()
	return nil
}

// goLexicalLookup preserves the Go package lookup entry point.
func goLexicalLookup(ctx *ResolverContext, call *basetypes.Edge, name string) basetypes.LexicalLookup {
	return lexicalLookup(ctx, call, name)
}

// lexicalLookup resolves file facts before supported package declaration environments.
func lexicalLookup(ctx *ResolverContext, call *basetypes.Edge, name string) basetypes.LexicalLookup {
	unknown := basetypes.LexicalLookup{State: basetypes.LexicalUnknown}
	if ctx == nil || call == nil || ctx.lexical == nil {
		return unknown
	}
	caller := ctx.nodeByID[call.From]
	if caller == nil {
		return unknown
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(call.SourceFile)}]
	if local, ok := call.Meta[basetypes.MetaImportLocalName].(string); ok && local != "" {
		name = local
	}
	at := basetypes.LexicalPosition{Line: call.Line, Column: call.SourceCol}
	result := index.Lookup(name, at)
	if edgeLanguage(call) == basetypes.LanguageCSharp {
		if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
			result = index.Lookup(local, at)
		}
	}
	if edgeLanguage(call) == basetypes.LanguageRust || edgeLanguage(call) == basetypes.LanguagePHP || edgeLanguage(call) == basetypes.LanguageC || edgeLanguage(call) == basetypes.LanguageCpp {
		if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
			name = local
		}
		namespace, _ := call.Meta[basetypes.MetaLexicalNamespace].(string)
		result = index.LookupNamespace(name, namespace, at)
	}
	if edgeLanguage(call) == basetypes.LanguageJava {
		namespace := basetypes.LexicalNamespaceMethod
		if selected, ok := call.Meta[basetypes.MetaLexicalNamespace].(string); ok && selected != "" {
			namespace = selected
			if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
				name = local
			}
		}
		if basetypes.ToNodeFromID(call.To).NodeKind == basetypes.KindType {
			namespace = basetypes.LexicalNamespaceType
		}
		result = index.LookupNamespace(name, namespace, at)
	}
	packageFallback := result.State == basetypes.LexicalAbsent || edgeLanguage(call) == basetypes.LanguageKotlin && result.BoundaryKind == basetypes.LexicalFile
	if !packageFallback || edgeLanguage(call) != basetypes.LanguageGo && edgeLanguage(call) != basetypes.LanguageKotlin {
		return result
	}
	pkg := ctx.lexical.packages[lexicalPackageIdentity(caller.ScopeID, call.SourceFile, caller.PkgName, edgeLanguage(call))]
	if pkg == nil || pkg.incomplete {
		return unknown
	}
	if binding, exists := pkg.bindings[name]; exists {
		if binding.Kind == basetypes.LexicalUnknown {
			return basetypes.LexicalLookup{State: basetypes.LexicalUnknown, Binding: binding}
		}
		if edgeLanguage(call) == basetypes.LanguageKotlin && binding.Kind != basetypes.LexicalFunction && binding.Kind != basetypes.LexicalType {
			return basetypes.LexicalLookup{State: basetypes.LexicalUnknown, Binding: binding, Deferred: true}
		}
		return basetypes.LexicalLookup{State: basetypes.LexicalBound, Binding: binding}
	}
	return result
}

// refreshLexicalDecision clears derived blockers after authoritative facts change.
func refreshLexicalDecision(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil || !supportsLexicalLanguage(edgeLanguage(edge)) || basetypes.OriginScore(edge.Origin) > basetypes.OriginScore(basetypes.OriginASTResolved) {
		return false
	}
	name, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if name == "" {
		return false
	}
	// C++ parser uncertainty also covers ADL and dependent call syntax.
	if edgeLanguage(edge) == basetypes.LanguageCpp && edge.Meta[basetypes.MetaLexicalState] == basetypes.LexicalUnknown {
		return false
	}
	result := lexicalLookup(ctx, edge, name)
	if result.State != basetypes.LexicalAbsent && !(result.State == basetypes.LexicalBound && (result.Binding.Kind == basetypes.LexicalFunction || result.Binding.Kind == basetypes.LexicalImport)) {
		return false
	}
	delete(edge.Meta, basetypes.MetaBuiltinShadowed)
	delete(edge.Meta, basetypes.MetaLexicalState)
	// C++ qualified calls retain the original namespace alias across resolver sessions.
	if edgeLanguage(edge) != basetypes.LanguageCpp {
		delete(edge.Meta, basetypes.MetaLexicalName)
	}
	edge.ResolutionEvidence &^= basetypes.EvidenceLexicalScope
	return true
}

// supportsLexicalLanguage identifies languages with persisted authoritative scope facts.
func supportsLexicalLanguage(language string) bool {
	switch language {
	case basetypes.LanguageGo, basetypes.LanguagePython, basetypes.LanguageJavaScript, basetypes.LanguageTypeScript, basetypes.LanguageKotlin, basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageRust, basetypes.LanguagePHP, basetypes.LanguageC, basetypes.LanguageCpp:
		return true
	default:
		return false
	}
}

// lexicalCandidateVisible prevents sibling source declarations from replacing the selected slot.
func lexicalCandidateVisible(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) bool {
	language := edgeLanguage(edge)
	if visible, applicable := cppLexicalCandidate(ctx, edge, node); applicable {
		return visible
	}
	if visible, applicable := cLexicalCandidate(ctx, edge, node); applicable {
		return visible
	}
	if visible, applicable := phpLexicalCandidate(ctx, edge, node); applicable {
		return visible
	}
	if visible, applicable := rustLexicalCandidate(ctx, edge, node); applicable {
		return visible
	}
	if language == basetypes.LanguageCSharp {
		if visible, applicable := csharpLexicalCandidate(ctx, edge, node); applicable {
			return visible
		}
	}
	if node.FilePath == "" || basetypes.ToNodeFromID(node.ID).SystemLayer != basetypes.SystemLayerNone {
		return true
	}
	if language == basetypes.LanguageJava && edge.Meta[basetypes.MetaLexicalNamespace] == basetypes.LexicalNamespaceMethod {
		selected := lexicalLookup(ctx, edge, basetypes.ToNodeFromID(edge.To).Name)
		if selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalFunction {
			positions := append([]basetypes.LexicalPosition{selected.Binding.Declaration}, selected.Binding.AdditionalDeclarations...)
			return canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && containsDeclaration(node, positions)
		}
	}
	if !supportsLexicalLanguage(language) || language == basetypes.LanguageGo || hasReceiverHint(edge) || edgeReceiverName(edge) != "" {
		return true
	}
	if imported, _ := edge.Meta[basetypes.MetaImportPath].(string); imported != "" {
		return true
	}
	target := basetypes.ToNodeFromID(edge.To)
	if target.NodeKind == basetypes.KindMethod && language != basetypes.LanguageJava || target.NodeKind == basetypes.KindType || target.TypeName != "" {
		return true
	}
	selected := lexicalLookup(ctx, edge, target.Name)
	if selected.State == basetypes.LexicalUnknown {
		return true
	}
	if selected.State != basetypes.LexicalBound || selected.Binding.Kind != basetypes.LexicalFunction {
		if language == basetypes.LanguageKotlin && selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalImport {
			return kotlinImportedCandidateVisible(ctx, edge, node, selected)
		}
		if language == basetypes.LanguageJava && selected.State == basetypes.LexicalBound && selected.Binding.Kind == basetypes.LexicalImport {
			return true
		}
		return false
	}
	if language == basetypes.LanguageKotlin {
		if applicable, visible := kotlinPackageCandidate(ctx, edge, node, selected); applicable {
			return visible
		}
	}
	if canonicalGraphPath(node.FilePath) != canonicalGraphPath(edge.SourceFile) {
		return false
	}
	positions := []basetypes.LexicalPosition{selected.Binding.Declaration}
	for _, at := range selected.Binding.AdditionalDeclarations {
		if !selected.Binding.Ordered || !lexical.Before(basetypes.LexicalPosition{Line: edge.Line, Column: edge.SourceCol}, at) {
			positions = append(positions, at)
		}
	}
	return containsDeclaration(node, positions)
}

// invalidateLexicalSourceTarget rechecks weak source targets after authoritative scope changes.
func invalidateLexicalSourceTarget(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls || basetypes.OriginScore(edge.Origin) > basetypes.OriginScore(basetypes.OriginASTResolved) {
		return false
	}
	node := ctx.nodeByID[edge.To]
	if node == nil || isBuiltinNode(node) || lexicalCandidateVisible(ctx, edge, node) && !lexicalCallableBlocked(ctx, edge, basetypes.ToNodeFromID(edge.To).Name) {
		return false
	}
	target := basetypes.ToNodeFromID(edge.To)
	target.IsResolved, target.SystemLayer = false, basetypes.SystemLayerNone
	if edgeLanguage(edge) == basetypes.LanguageKotlin && lexicalLookup(ctx, edge, target.Name).State == basetypes.LexicalAbsent {
		target = basetypes.ToNode{Name: target.Name, Language: target.Language, NodeKind: basetypes.KindFunction, ArgCount: target.ArgCount}
	}
	queueResolverRetarget(ctx, edge, target.ToNodeID())
	return true
}
