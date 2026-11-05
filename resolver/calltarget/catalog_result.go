package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// factoryResultProjection preserves the catalog's required result-unwrapping evidence.
func factoryResultProjection(model *basetypes.ContentModel) string {
	if model == nil {
		return ""
	}
	return model.ResultProjection
}

// lookupMethodResultAPI keeps method-produced receiver identity in its declared package and await carrier.
func lookupMethodResultAPI(language, packagePath, receiverType, name string) (resolverFactorySpec, bool) {
	if method, ok := stdlib.LookupReceiverMethod(language, packagePath, receiverType, name); ok && method.ReturnType != "" {
		return resolverFactorySpec{language: method.Language, packagePath: method.PackagePath, name: method.Name, resultProjection: factoryResultProjection(method.ContentModel),
			returnType: method.ReturnType, awaitedReturnType: method.AwaitedReturnType, returnPackage: method.ReturnPackage,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleStandardLibrary}, true
	}
	if method, ok := externalapi.LookupReceiverMethod(language, packagePath, receiverType, name); ok && method.ReturnType != "" {
		return resolverFactorySpec{language: method.Language, packagePath: method.PackagePath, name: method.Name, resultProjection: factoryResultProjection(method.ContentModel),
			returnType: method.ReturnType, awaitedReturnType: method.AwaitedReturnType, returnPackage: method.ReturnPackage,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleDependency}, true
	}
	return resolverFactorySpec{}, false
}
