package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// resolveIncludedCatalogCall retains explicit external header and qualified namespace evidence.
func (r *Resolver) resolveIncludedCatalogCall(ctx *ResolverContext, edge *basetypes.Edge) bool {
	imported, ok := includedCatalogSymbol(ctx, edge)
	if !ok {
		return false
	}
	target := basetypes.ToNodeFromID(edge.To)
	markResolvedImportPath(edge, imported.importPath)
	return r.resolveUnmatchedImportedSymbol(ctx, edge, target, imported)
}

// resolveIncludedCatalogMethod requires an actual receiver declaration and matching public header.
func (r *Resolver) resolveIncludedCatalogMethod(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, name string) (bool, error) {
	if ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || edgeLanguage(edge) != basetypes.LanguageCpp {
		return false, nil
	}
	selected := lexicalLookup(ctx, edge, edgeReceiverName(edge))
	if !basetypes.HasLexicalStorageBinding(selected) || selected.Deferred || selected.Dynamic ||
		(selected.State != basetypes.LexicalBound && selected.State != basetypes.LexicalUninitialized) {
		return false, nil
	}
	qualified, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	position := strings.LastIndex(qualified, "::")
	if position <= 0 || position+2 >= len(qualified) {
		return false, nil
	}
	namespace, receiver := qualified[:position], qualified[position+2:]
	if !catalogHeaderNamespaceAbsent(ctx, edge, namespace) || catalogHeaderSourceExists(ctx, receiver, qualified) || catalogHeaderSourceExists(ctx, name, qualified+"::"+name) {
		return false, nil
	}
	pkg := includedCatalogMethodPackage(ctx, edge, namespace, receiver, name)
	if pkg == "" {
		return false, nil
	}
	target.NodeKind, target.TypeName, target.Language = basetypes.KindMethod, receiver, basetypes.LanguageCpp
	resolved, err := r.resolveCatalogImportedCallable(ctx, edge, target, importedSymbol{name: name, importPath: pkg, moduleClass: basetypes.ModuleDependency})
	if resolved {
		markResolvedImportPath(edge, pkg)
	}
	return resolved, err
}

// includedCatalogMethodPackage accepts only an exact matching included method signature.
func includedCatalogMethodPackage(ctx *ResolverContext, edge *basetypes.Edge, namespace, receiver, name string) string {
	for _, binding := range ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if binding.BindingKind != basetypes.ImportBindingKindInclude || binding.ModuleClass != basetypes.ModuleDependency || binding.StartLine <= 0 || binding.StartLine >= edge.Line || len(binding.CandidateUnitIDs) != 0 {
			continue
		}
		header, found := externalapi.LookupHeader(basetypes.LanguageCpp, binding.ImportPath)
		if !found || header.Namespace != namespace {
			continue
		}
		method, found := externalapi.LookupReceiverMethod(basetypes.LanguageCpp, header.PackagePath, receiver, name)
		if found && edge.ArgCount != nil && edge.ArgCount.IsExact() && method.ArgCount != nil && method.ArgCount.Contains(edge.ArgCount.Min) {
			return header.PackagePath
		}
	}
	return ""
}

// includedCatalogSymbol requires an absent source namespace and an exact external public header.
func includedCatalogSymbol(ctx *ResolverContext, edge *basetypes.Edge) (importedSymbol, bool) {
	if ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || edgeLanguage(edge) != basetypes.LanguageCpp || hasReceiverHint(edge) {
		return importedSymbol{}, false
	}
	selected := lexicalLookup(ctx, edge, basetypes.ToNodeFromID(edge.To).Name)
	if selected.State != basetypes.LexicalAbsent || selected.Dynamic || selected.Deferred || cppLexicalBlocked(ctx, edge, basetypes.ToNodeFromID(edge.To).Name) {
		return importedSymbol{}, false
	}
	qualified := cppQualifiedCallName(edge, selected.Binding)
	position := strings.LastIndex(qualified, "::")
	if position <= 0 {
		return importedSymbol{}, false
	}
	namespace, name := qualified[:position], qualified[position+2:]
	if !catalogHeaderNamespaceAbsent(ctx, edge, namespace) || catalogHeaderSourceExists(ctx, name, qualified) {
		return importedSymbol{}, false
	}
	for _, binding := range ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if binding.BindingKind != basetypes.ImportBindingKindInclude || binding.ModuleClass != basetypes.ModuleDependency || binding.StartLine <= 0 || binding.StartLine >= edge.Line || len(binding.CandidateUnitIDs) != 0 {
			continue
		}
		header, found := externalapi.LookupHeader(basetypes.LanguageCpp, binding.ImportPath)
		if !found || header.Namespace != namespace {
			continue
		}
		function, found := externalapi.LookupFunction(basetypes.LanguageCpp, header.PackagePath, name)
		if found && edge.ArgCount != nil && edge.ArgCount.IsExact() && function.ArgCount != nil && function.ArgCount.Contains(edge.ArgCount.Min) {
			return importedSymbol{name: name, importPath: header.PackagePath, moduleClass: basetypes.ModuleDependency}, true
		}
	}
	return importedSymbol{}, false
}

// catalogHeaderNamespaceAbsent consults the actual qualifier rather than a projected callee spelling.
func catalogHeaderNamespaceAbsent(ctx *ResolverContext, edge *basetypes.Edge, namespace string) bool {
	root, _, _ := strings.Cut(namespace, "::")
	lookup := *edge
	lookup.Meta = graphcopy.CloneMeta(edge.Meta)
	delete(lookup.Meta, basetypes.MetaLexicalName)
	delete(lookup.Meta, basetypes.MetaImportLocalName)
	selected := lexicalLookup(ctx, &lookup, root)
	return selected.State == basetypes.LexicalAbsent && !selected.Dynamic && !selected.Deferred
}

// catalogHeaderSourceExists preserves source declarations ahead of external header metadata.
func catalogHeaderSourceExists(ctx *ResolverContext, name, qualified string) bool {
	for _, node := range ctx.nodesByName[name] {
		if node != nil && node.FilePath != "" && !isBuiltinNode(node) && cppNodeQualifiedName(node) == qualified {
			return true
		}
	}
	return false
}
