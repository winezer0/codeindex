package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// receiverCatalogReturnType projects a proven external call's exact catalog signature.
func receiverCatalogReturnType(ctx *ResolverContext, node *basetypes.Node, binding *basetypes.Edge) (string, bool) {
	if node == nil || binding == nil || basetypes.IsCandidateNode(node) {
		return "", false
	}
	// A candidate return binding cannot establish content flow, but an exact
	// external call target still declares the static return type. The caller
	// validates the callsite target before reaching this type projection.
	if basetypes.IsCandidateValueEdge(binding) && binding.Meta[basetypes.MetaReturnsToCall] != true {
		return "", false
	}
	if node.DeclarationOrigin != basetypes.DeclarationSynthetic || node.ResolutionState != basetypes.ResolutionExternal {
		return "", false
	}
	if node.ModuleClass != basetypes.ModuleStandardLibrary && node.ModuleClass != basetypes.ModuleDependency {
		return "", false
	}
	spec, found := (factoryCatalogAdapter{}).LookupFactory(node.Language, node.PkgName, node.Name, node.TypeName)
	if !found && node.TypeName == "" {
		spec, found = lookupFunctionResultAPI(node.Language, node.PkgName, node.Name)
	}
	if !found {
		return "", false
	}
	if len(spec.Signatures) > 0 {
		selected, matched := callshape.Select(node.Language, spec.Signatures, bindingCallShape(ctx, binding))
		if !matched {
			return "", true
		}
		spec.ReturnTypes = selected.ReturnTypes
		if selected.ContentModel != nil {
			spec.ResultProjection = selected.ContentModel.ResultProjection
		}
	}
	if spec.ArgCount != nil && node.ArgCount != nil && !spec.ArgCount.Intersects(*node.ArgCount) {
		return "", true
	}
	signature := langmeta.ReturnSignature{ReturnTypes: spec.ReturnTypes, AwaitedReturnType: spec.AwaitedReturnType,
		ReturnPackage: spec.ReturnPackage, ResultProjection: spec.ResultProjection}
	pkg, name := signature.ReceiverAt(node.Language, spec.PackagePath, edgeReturnPosition(binding),
		binding.Meta[basetypes.MetaCallResultAwaited] == true, binding.Meta[basetypes.MetaCallResultSucceeded] == true)
	// Only an unqualified primitive or an explicitly builtin-owned return can
	// acquire builtin identity. A qualified dependency homonym retains its owner.
	raw := langmeta.ReturnTypeAt(spec.ReturnTypes, edgeReturnPosition(binding))
	if node.Language == basetypes.LanguagePython && (raw == name || pkg == "builtins") && builtin.LookupKind(node.Language, name, basetypes.KindType) {
		return name, true
	}
	_, standard := stdlib.LookupType(node.Language, pkg, name)
	_, external := externalapi.LookupType(node.Language, pkg, name)
	if !standard && !external {
		// A primitive, generic placeholder or unknown carrier cannot identify a receiver.
		return "", true
	}
	return qualifiedReceiverType(pkg, name, name), true
}
