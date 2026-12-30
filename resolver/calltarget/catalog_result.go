package calltarget

import (
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// lookupFunctionResultAPI reads declared return slots of non-factory catalog functions.
func lookupFunctionResultAPI(language, packagePath, name string) (callresolution.FactorySpec, bool) {
	if function, ok := stdlib.LookupFunction(language, packagePath, name); ok && (len(function.ReturnTypes) > 0 || len(function.Signatures) > 0) {
		return callresolution.FactorySpec{Language: function.Language, PackagePath: function.PackagePath,
			Signatures:  function.Signatures,
			ReturnTypes: append([]string(nil), function.ReturnTypes...), ArgCount: function.ArgCount,
			ResultProjection: factoryResultProjection(function.ContentModel)}, true
	}
	if function, ok := externalapi.LookupFunction(language, packagePath, name); ok && len(function.ReturnTypes) > 0 {
		return callresolution.FactorySpec{Language: function.Language, PackagePath: function.PackagePath,
			ReturnTypes: append([]string(nil), function.ReturnTypes...), ArgCount: function.ArgCount,
			ResultProjection: factoryResultProjection(function.ContentModel)}, true
	}
	return callresolution.FactorySpec{}, false
}

// factoryResultProjection preserves the catalog's required result-unwrapping evidence.
func factoryResultProjection(model *basetypes.ContentModel) string {
	if model == nil {
		return ""
	}
	return model.ResultProjection
}

// lookupMethodResultAPI keeps method-produced receiver identity in its declared package and await carrier.
func lookupMethodResultAPI(language, packagePath, receiverType, name string) (resolverFactorySpec, bool) {
	if method, ok := stdlib.LookupReceiverMethod(language, packagePath, receiverType, name); ok && (len(method.ReturnTypes) > 0 || len(method.Signatures) > 0) {
		return resolverFactorySpec{language: method.Language, packagePath: method.PackagePath, name: method.Name, resultProjection: factoryResultProjection(method.ContentModel),
			signatures:  method.Signatures,
			returnTypes: append([]string(nil), method.ReturnTypes...), awaitedReturnType: method.AwaitedReturnType, returnPackage: method.ReturnPackage,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleStandardLibrary}, true
	}
	if method, ok := externalapi.LookupReceiverMethod(language, packagePath, receiverType, name); ok && len(method.ReturnTypes) > 0 {
		return resolverFactorySpec{language: method.Language, packagePath: method.PackagePath, name: method.Name, resultProjection: factoryResultProjection(method.ContentModel),
			returnTypes: append([]string(nil), method.ReturnTypes...), awaitedReturnType: method.AwaitedReturnType, returnPackage: method.ReturnPackage,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleDependency}, true
	}
	return resolverFactorySpec{}, false
}
