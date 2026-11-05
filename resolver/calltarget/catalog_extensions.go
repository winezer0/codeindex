package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

type importedExtensionCatalog struct {
	factoryCatalogAdapter
	method externalapi.Method
}

// LookupMethod confirms the imported extension against the actual factory receiver's owning package.
func (catalog importedExtensionCatalog) LookupMethod(language, packagePath, receiverType, name string) (callresolution.FactoryMethodSpec, bool) {
	method := catalog.method
	if language == method.Language && packagePath == method.ReceiverPackage && receiverType == method.ReceiverType && name == method.Name {
		return callresolution.FactoryMethodSpec{ArgCount: method.ArgCount}, true
	}
	return callresolution.FactoryMethodSpec{}, false
}

// resolveImportedExtension requires both an exact named import and a uniquely proven factory receiver.
func (r *Resolver) resolveImportedExtension(ctx *ResolverContext, edge *basetypes.Edge, name string) (bool, error) {
	if r == nil || ctx == nil || edge == nil || edge.Kind != basetypes.EdgeCalls || edgeLanguage(edge) != basetypes.LanguageKotlin || len(basetypes.CallReceiverValues(edge.Meta)) != 1 {
		return false, nil
	}
	if edge.ArgCount == nil || !edge.ArgCount.IsExact() {
		return false, nil
	}
	if alias, _ := edge.Meta[basetypes.MetaImportLocalName].(string); alias != "" {
		name = alias
	}
	for _, node := range ctx.nodesByName[name] {
		if node.DeclarationOrigin == basetypes.DeclarationSource && node.FilePath == edge.SourceFile {
			return false, nil
		}
	}
	var selected *externalapi.Method
	for _, binding := range ctx.bindingsByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if binding.BindingKind != basetypes.ImportBindingKindNamed || binding.LocalName != name || binding.StartLine <= 0 || binding.StartLine >= edge.Line {
			continue
		}
		packagePath := strings.ReplaceAll(binding.ImportPath, "/", ".")
		for _, candidate := range externalapi.FindReceiverMethodCandidatesByName(basetypes.LanguageKotlin, binding.ImportedName) {
			method := candidate.Method
			if method.PackagePath != packagePath || method.ReceiverPackage == "" || !stdlib.ArityCompatible(method.ArgCount, receiverCallArgCount(edge)) {
				continue
			}
			request := r.factoryReceiverRequest(ctx, edge, method.Name)
			request.Catalog = importedExtensionCatalog{method: method}
			receiver := callresolution.InferFactoryReceiver(request)
			if receiver.PackagePath != method.ReceiverPackage || receiver.ReceiverType != method.ReceiverType {
				continue
			}
			if selected != nil && (selected.PackagePath != method.PackagePath || selected.ReceiverType != method.ReceiverType || selected.Name != method.Name) {
				return false, nil
			}
			selected = &method
		}
	}
	if selected == nil {
		return false, nil
	}
	markResolvedImportPath(edge, selected.PackagePath)
	edge.Meta[basetypes.MetaReceiverType] = selected.ReceiverType
	edge.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
	return r.resolveExternalMethod(ctx, edge, resolverMethodSpec{language: selected.Language, packagePath: selected.PackagePath, receiverType: selected.ReceiverType, name: selected.Name, argCount: selected.ArgCount, paramTypes: selected.ParamTypes, moduleClass: basetypes.ModuleDependency, origin: basetypes.OriginASTResolved})
}
