package callresolution

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta"
	"github.com/winezer0/parser/langmeta/callshape"
)

// FactoryCallee describes the resolved callable that produced a receiver value.
type FactoryCallee struct {
	ArgumentTypes []string
	Expanded      bool
	ReceiverType  string
	Language      string
	PackagePath   string
	Name          string
	ArgCount      *basetypes.ArityRange
}

// FactoryBindingFact describes one receiver assignment and its factory callee.
type FactoryBindingFact struct {
	ReturnPosition int
	Succeeded      bool
	Awaited        bool
	Identity       string
	Line           int
	Callee         FactoryCallee
}

// FactorySpec describes a catalog factory return contract.
type FactorySpec struct {
	Signatures        []callshape.Signature
	ResultProjection  string
	AwaitedReturnType string
	ReturnPackage     string
	Language          string
	PackagePath       string
	ReturnTypes       []string
	ArgCount          *basetypes.ArityRange
}

// FactoryMethodSpec describes a method supported by a factory return type.
type FactoryMethodSpec struct {
	Signatures []callshape.Signature
	ArgCount   *basetypes.ArityRange
}

// FactoryCatalog exposes the catalog facts required by factory receiver inference.
type FactoryCatalog interface {
	LookupFactory(language, packagePath, name, receiverType string) (FactorySpec, bool)
	LookupMethod(language, packagePath, receiverType, methodName string) (FactoryMethodSpec, bool)
}

// FactoryFieldCatalog optionally supplies an exact field type of a proven factory result.
type FactoryFieldCatalog interface {
	LookupField(language, packagePath, receiverType, field string) (FactoryReceiverResult, bool)
}

// FactoryReceiverRequest contains one factory receiver inference query.
type FactoryReceiverRequest struct {
	FieldName  string
	Bindings   []FactoryBindingFact
	MethodName string
	CallArity  *basetypes.ArityRange
	Catalog    FactoryCatalog
}

// FactoryReceiverResult identifies a catalog-confirmed receiver type.
type FactoryReceiverResult struct {
	ReceiverType string
	PackagePath  string
}

// InferFactoryReceiver resolves a latest unique assignment through factory and method contracts.
func InferFactoryReceiver(request FactoryReceiverRequest) FactoryReceiverResult {
	binding, ok := selectFactoryBinding(request.Bindings)
	if !ok || request.Catalog == nil || request.MethodName == "" {
		return FactoryReceiverResult{}
	}
	callee := binding.Callee
	if callee.Language == "" || callee.PackagePath == "" || callee.Name == "" {
		return FactoryReceiverResult{}
	}
	factory, ok := request.Catalog.LookupFactory(callee.Language, callee.PackagePath, callee.Name, callee.ReceiverType)
	if !ok || !arityCompatible(factory.ArgCount, callee.ArgCount) || factory.Language == "" || factory.PackagePath == "" {
		return FactoryReceiverResult{}
	}
	if len(factory.Signatures) > 0 {
		selected, matched := callshape.Select(factory.Language, factory.Signatures, callshape.Call{Arity: callee.ArgCount, ArgumentTypes: callee.ArgumentTypes, Expanded: callee.Expanded})
		if !matched {
			return FactoryReceiverResult{}
		}
		factory.ReturnTypes = selected.ReturnTypes
		factory.ResultProjection = ""
		if selected.ContentModel != nil {
			factory.ResultProjection = selected.ContentModel.ResultProjection
		}
	}
	signature := langmeta.ReturnSignature{ReturnTypes: factory.ReturnTypes, AwaitedReturnType: factory.AwaitedReturnType, ReturnPackage: factory.ReturnPackage, ResultProjection: factory.ResultProjection}
	returnPackage, returnType := signature.ReceiverAt(factory.Language, factory.PackagePath, binding.ReturnPosition, binding.Awaited, binding.Succeeded)
	if returnType == "" || returnPackage == "" {
		return FactoryReceiverResult{}
	}
	if request.FieldName != "" {
		catalog, supportsFields := request.Catalog.(FactoryFieldCatalog)
		if !supportsFields {
			return FactoryReceiverResult{}
		}
		field, found := catalog.LookupField(factory.Language, returnPackage, returnType, request.FieldName)
		if !found || field.ReceiverType == "" || field.PackagePath == "" {
			return FactoryReceiverResult{}
		}
		returnType, returnPackage = field.ReceiverType, field.PackagePath
	}
	method, ok := request.Catalog.LookupMethod(factory.Language, returnPackage, returnType, request.MethodName)
	if !ok || !arityCompatible(method.ArgCount, request.CallArity) {
		return FactoryReceiverResult{}
	}
	if len(method.Signatures) > 0 {
		if _, matched := callshape.Select(factory.Language, method.Signatures, callshape.Call{Arity: request.CallArity}); !matched {
			return FactoryReceiverResult{}
		}
	}
	return FactoryReceiverResult{ReceiverType: returnType, PackagePath: returnPackage}
}

// selectFactoryBinding returns the latest assignment when all facts identify one target.
func selectFactoryBinding(bindings []FactoryBindingFact) (FactoryBindingFact, bool) {
	groups := make(map[string][]FactoryBindingFact)
	for _, binding := range bindings {
		if binding.Identity != "" {
			groups[binding.Identity] = append(groups[binding.Identity], binding)
		}
	}
	if len(groups) != 1 {
		return FactoryBindingFact{}, false
	}
	var selected FactoryBindingFact
	latestLine := -1
	ambiguous := false
	for _, group := range groups {
		for _, binding := range group {
			if binding.Line > latestLine {
				selected, latestLine, ambiguous = binding, binding.Line, false
			} else if binding.Line == latestLine {
				ambiguous = true
			}
		}
	}
	return selected, selected.Identity != "" && !ambiguous
}

// arityCompatible treats missing arity as advisory and rejects only disjoint ranges.
func arityCompatible(expected, actual *basetypes.ArityRange) bool {
	return expected == nil || actual == nil || expected.Intersects(*actual)
}
