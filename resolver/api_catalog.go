package resolver

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

type resolverFactorySpec struct {
	language    string
	packagePath string
	name        string
	returnType  string
	argCount    *basetypes.ArityRange
	moduleClass basetypes.ModuleClass
	origin      string
}

type resolverMethodSpec struct {
	language     string
	packagePath  string
	receiverType string
	name         string
	argCount     *basetypes.ArityRange
	moduleClass  basetypes.ModuleClass
	origin       string
}

func lookupReceiverAPI(edge *basetypes.Edge, receiverType, methodName string) (resolverMethodSpec, bool) {
	if edge == nil || receiverType == "" || methodName == "" {
		return resolverMethodSpec{}, false
	}
	return lookupReceiverAPIByPath(edgeLanguage(edge), exactImportPath(edge), receiverType, methodName)
}

func lookupReceiverAPIByPath(language, packagePath, receiverType, methodName string) (resolverMethodSpec, bool) {
	if language == "" || packagePath == "" {
		return resolverMethodSpec{}, false
	}
	if method, ok := stdlib.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok {
		return resolverMethodSpec{
			language: method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleStandardLibrary,
			origin: basetypes.OriginASTResolved,
		}, true
	}
	if method, ok := externalapi.LookupReceiverMethod(language, packagePath, receiverType, methodName); ok {
		return resolverMethodSpec{
			language: method.Language, packagePath: method.PackagePath,
			receiverType: method.ReceiverType, name: method.Name,
			argCount: method.ArgCount, moduleClass: basetypes.ModuleDependency,
			origin: basetypes.OriginASTInferred,
		}, true
	}
	return resolverMethodSpec{}, false
}

func lookupFactoryAPI(language, packagePath, name string) (resolverFactorySpec, bool) {
	if language == "" || packagePath == "" || name == "" {
		return resolverFactorySpec{}, false
	}
	if factory, ok := stdlib.LookupFactoryReturn(language, packagePath, name); ok {
		return resolverFactorySpec{
			language: factory.Language, packagePath: factory.PackagePath,
			name: factory.Name, returnType: factory.ReturnType,
			argCount: factory.ArgCount, moduleClass: basetypes.ModuleStandardLibrary,
			origin: basetypes.OriginASTResolved,
		}, true
	}
	if factory, ok := externalapi.LookupFactoryReturn(language, packagePath, name); ok {
		return resolverFactorySpec{
			language: factory.Language, packagePath: factory.PackagePath,
			name: factory.Name, returnType: factory.ReturnType,
			argCount: factory.ArgCount, moduleClass: basetypes.ModuleDependency,
			origin: basetypes.OriginASTInferred,
		}, true
	}
	return resolverFactorySpec{}, false
}

func apiArityCompatible(expected, actual *basetypes.ArityRange) bool {
	if expected == nil || actual == nil {
		return true
	}
	return expected.Intersects(*actual)
}
