package calltarget

import (
	"sort"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

type lexicalPackageKey = lexical.PackageKey
type lexicalPackage = lexical.Package

type lexicalContext struct {
	files                  map[importBindingFileKey]*lexical.Index
	decoded                map[string]resolverLexicalSnapshot
	packages               map[lexicalPackageKey]*lexicalPackage
	csharpGlobalBoundaries map[string]bool
	phpFunctions           map[string][]*basetypes.Node
	callables              map[lexicalCallableKey][]*basetypes.Node
}

type lexicalCallableKey struct {
	scopeID, filePath, language string
	position                    string
}

// buildLexicalFacts validates every file snapshot and prepares only the requested query indexes.
func (ctx *ResolverContext) buildLexicalFacts(previous map[string]resolverLexicalSnapshot, purpose resolverContextPurpose) error {
	ctx.lexical = &lexicalContext{files: make(map[importBindingFileKey]*lexical.Index), packages: make(map[lexicalPackageKey]*lexicalPackage), csharpGlobalBoundaries: make(map[string]bool)}
	ctx.lexical.callables = make(map[lexicalCallableKey][]*basetypes.Node)
	if previous != nil {
		ctx.lexical.decoded = make(map[string]resolverLexicalSnapshot)
	}
	capacity := len(ctx.nodeByID)
	if purpose == resolverContextPending {
		capacity = len(ctx.fileByPath)
	}
	ids := make([]string, 0, capacity)
	for id, node := range ctx.nodeByID {
		// Pending source resolution consumes structural graph facts, not callable/package lookups.
		// Keep file decoding, language eligibility and deterministic error order.
		if purpose == resolverContextPending && node.Kind != basetypes.KindFile {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		node := ctx.nodeByID[id]
		if purpose == resolverContextFull && isCallableCandidate(node) {
			position := (basetypes.LexicalPosition{Line: node.StartLine, Column: node.StartCol}).Identity()
			if declaration, ok := node.Meta[basetypes.MetaLexicalDeclaration].(string); ok && declaration != "" {
				position = declaration
			}
			key := lexicalCallableKey{node.ScopeID, canonicalGraphPath(node.FilePath), node.Language, position}
			ctx.lexical.callables[key] = append(ctx.lexical.callables[key], node)
		}
		if node.Kind != basetypes.KindFile || !supportsLexicalLanguage(node.Language) {
			continue
		}
		if node.Language == basetypes.LanguageCSharp && node.Meta[basetypes.MetaGlobalLexicalBoundary] == true {
			ctx.lexical.csharpGlobalBoundaries[node.ScopeID] = true
		}
		index, err := decodeResolverLexical(node, previous, ctx.lexical.decoded)
		if err != nil {
			return err
		}
		ctx.lexical.files[importBindingFileKey{scopeID: node.ScopeID, filePath: canonicalGraphPath(node.FilePath)}] = index
		if purpose == resolverContextFull {
			ctx.addLexicalPackageFile(node, index)
		}
	}
	if purpose == resolverContextFull {
		ctx.indexPHPFunctions()
	}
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
	// The target stays unchanged throughout this read-only lookup.
	target := ctx.targetIdentity(call)
	if target.Language == "" {
		target.Language = caller.Language
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(call.SourceFile)}]
	if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
		name = local
	}
	if local, ok := call.Meta[basetypes.MetaImportLocalName].(string); ok && local != "" {
		name = local
	}
	at := basetypes.LexicalPosition{Line: call.Line, Column: call.SourceCol}
	result := index.Lookup(name, at)
	if target.Language == basetypes.LanguageCSharp {
		if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
			result = index.Lookup(local, at)
		}
	}
	if target.Language == basetypes.LanguageRust || target.Language == basetypes.LanguagePHP || target.Language == basetypes.LanguageC || target.Language == basetypes.LanguageCpp {
		if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
			name = local
		}
		namespace, _ := call.Meta[basetypes.MetaLexicalNamespace].(string)
		result = index.LookupNamespace(name, namespace, at)
	}
	if target.Language == basetypes.LanguageJava {
		namespace := basetypes.LexicalNamespaceMethod
		if selected, ok := call.Meta[basetypes.MetaLexicalNamespace].(string); ok && selected != "" {
			namespace = selected
			if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
				name = local
			}
		}
		if target.NodeKind == basetypes.KindType {
			namespace = basetypes.LexicalNamespaceType
		}
		result = index.LookupNamespace(name, namespace, at)
	}
	pkg := ctx.lexical.packages[lexicalPackageIdentity(caller.ScopeID, call.SourceFile, caller.PkgName, target.Language)]
	return pkg.Lookup(name, target.Language, result)
}

// refreshLexicalDecision clears derived blockers after authoritative facts change.
func refreshLexicalDecision(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil || !supportsLexicalLanguage(ctx.lexicalLanguage(edge)) || basetypes.OriginScore(edge.Origin) > basetypes.OriginScore(basetypes.OriginASTResolved) {
		return false
	}
	name, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if name == "" {
		return false
	}
	// C++ parser uncertainty also covers ADL and dependent call syntax.
	if ctx.lexicalLanguage(edge) == basetypes.LanguageCpp && edge.Meta[basetypes.MetaLexicalState] == basetypes.LexicalUnknown {
		return false
	}
	result := lexicalLookup(ctx, edge, name)
	if result.State == basetypes.LexicalBound && !result.Deferred && !result.Dynamic && lexicalSelectedCallable(edge, result.Binding, ctx.nodeByID[edge.To]) {
		return false
	}
	if result.State != basetypes.LexicalAbsent && !(result.State == basetypes.LexicalBound && (result.Binding.Kind == basetypes.LexicalFunction || result.Binding.Kind == basetypes.LexicalImport)) {
		return false
	}
	delete(edge.Meta, basetypes.MetaBuiltinShadowed)
	delete(edge.Meta, basetypes.MetaLexicalState)
	if edge.Meta[basetypes.MetaCallableParameterCandidate] == true {
		delete(edge.Meta, basetypes.MetaCallableParameterCandidate)
		delete(edge.Meta, basetypes.MetaFnValueName)
		delete(edge.Meta, basetypes.MetaRefContext)
		basetypes.ClearCandidateEvidence(edge)
	}
	// C++ qualified calls retain the original namespace alias across resolver sessions.
	if ctx.lexicalLanguage(edge) != basetypes.LanguageCpp {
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
	language := ctx.lexicalLanguage(edge)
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
	if node.FilePath == "" || node.SystemLayer != basetypes.SystemLayerNone {
		return true
	}
	if language == basetypes.LanguageJava && edge.Meta[basetypes.MetaLexicalNamespace] == basetypes.LexicalNamespaceMethod {
		selected := lexicalLookup(ctx, edge, ctx.targetIdentity(edge).Name)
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
	target := ctx.targetIdentity(edge)
	if target.NodeKind == basetypes.KindMethod && language != basetypes.LanguageJava || target.NodeKind == basetypes.KindType || target.TypeName != "" {
		return true
	}
	selected := lexicalLookup(ctx, edge, target.Name)
	if selected.State == basetypes.LexicalBound && !selected.Deferred && !selected.Dynamic && lexicalSelectedCallable(edge, selected.Binding, node) {
		return true
	}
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
	if node == nil || isBuiltinNode(node) || lexicalCandidateVisible(ctx, edge, node) && !lexicalCallableBlocked(ctx, edge, ctx.targetIdentity(edge).Name) {
		return false
	}
	target := ctx.targetIdentity(edge)
	target.IsResolved, target.SystemLayer = false, basetypes.SystemLayerNone
	if ctx.lexicalLanguage(edge) == basetypes.LanguageKotlin && lexicalLookup(ctx, edge, target.Name).State == basetypes.LexicalAbsent {
		target = basetypes.ToNode{Name: target.Name, Language: target.Language, NodeKind: basetypes.KindFunction, ArgCount: target.ArgCount}
	}
	queueResolverUnresolvedTarget(ctx, edge, target)
	return true
}
