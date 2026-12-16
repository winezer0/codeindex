package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// receiverCatalogReturnType projects a proven external call's exact catalog signature.
func receiverCatalogReturnType(node *basetypes.Node, binding *basetypes.Edge) (string, bool) {
	if node == nil || binding == nil || basetypes.IsCandidateNode(node) || basetypes.IsCandidateValueEdge(binding) {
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
	if spec.ArgCount != nil && node.ArgCount != nil && !spec.ArgCount.Intersects(*node.ArgCount) {
		return "", true
	}
	signature := langmeta.ReturnSignature{ReturnTypes: spec.ReturnTypes, AwaitedReturnType: spec.AwaitedReturnType,
		ReturnPackage: spec.ReturnPackage, ResultProjection: spec.ResultProjection}
	pkg, name := signature.ReceiverAt(node.Language, spec.PackagePath, edgeReturnPosition(binding),
		binding.Meta[basetypes.MetaCallResultAwaited] == true, binding.Meta[basetypes.MetaCallResultSucceeded] == true)
	_, standard := stdlib.LookupType(node.Language, pkg, name)
	_, external := externalapi.LookupType(node.Language, pkg, name)
	if !standard && !external {
		// A primitive, generic placeholder or unknown carrier cannot identify a receiver.
		return "", true
	}
	return qualifiedReceiverType(pkg, name, name), true
}
