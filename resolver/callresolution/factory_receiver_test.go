package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

type factoryCatalog struct {
	factory       FactorySpec
	method        FactoryMethodSpec
	factoryOK     bool
	methodOK      bool
	methodPackage string
}

func (catalog factoryCatalog) LookupFactory(_, _, _, _ string) (FactorySpec, bool) {
	return catalog.factory, catalog.factoryOK
}

func (catalog factoryCatalog) LookupMethod(_, packagePath, _, _ string) (FactoryMethodSpec, bool) {
	return catalog.method, catalog.methodOK && (catalog.methodPackage == "" || catalog.methodPackage == packagePath)
}

// TestInferFactoryReceiver verifies temporal selection and catalog compatibility.
func TestInferFactoryReceiver(t *testing.T) {
	t.Parallel()
	zero := basetypes.ExactArity(0)
	one := basetypes.ExactArity(1)
	validCatalog := factoryCatalog{
		factory: FactorySpec{Language: basetypes.LanguageGo, PackagePath: "example/client", ReturnType: "Client", ArgCount: &zero},
		method:  FactoryMethodSpec{ArgCount: &one}, factoryOK: true, methodOK: true,
	}
	valid := FactoryBindingFact{Identity: "receiver", Line: 8, Callee: FactoryCallee{Language: basetypes.LanguageGo, PackagePath: "example/client", Name: "New", ArgCount: &zero}}
	other := FactoryBindingFact{Identity: "other", Line: 9}
	asyncCatalog := validCatalog
	asyncCatalog.factory.ReturnType = "Task"
	asyncCatalog.factory.AwaitedReturnType = "Response"
	awaited := valid
	awaited.Awaited = true
	crossPackage := validCatalog
	crossPackage.factory.ReturnPackage = "example/response"
	crossPackage.methodPackage = "example/response"
	wrongPackage := crossPackage
	wrongPackage.methodPackage = "example/other"
	tests := []struct {
		name     string
		request  FactoryReceiverRequest
		wantType string
		wantPath string
	}{
		{name: "cross package result", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", CallArity: &one, Catalog: crossPackage}, wantType: "Client", wantPath: "example/response"},
		{name: "cross package cannot use homonym", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", CallArity: &one, Catalog: wrongPackage}},
		{name: "await unwraps carrier", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{awaited}, MethodName: "Send", CallArity: &one, Catalog: asyncCatalog}, wantType: "Response", wantPath: "example/client"},
		{name: "unawaited keeps carrier", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", CallArity: &one, Catalog: asyncCatalog}, wantType: "Task", wantPath: "example/client"},
		{name: "resolved", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", CallArity: &one, Catalog: validCatalog}, wantType: "Client", wantPath: "example/client"},
		{name: "latest assignment", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{{Identity: "receiver", Line: 3}, valid}, MethodName: "Send", CallArity: &one, Catalog: validCatalog}, wantType: "Client", wantPath: "example/client"},
		{name: "different targets", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid, other}, MethodName: "Send", Catalog: validCatalog}},
		{name: "latest tie", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid, valid}, MethodName: "Send", Catalog: validCatalog}},
		{name: "missing callee", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{{Identity: "receiver", Line: 8}}, MethodName: "Send", Catalog: validCatalog}},
		{name: "missing catalog", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send"}},
		{name: "factory miss", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", Catalog: factoryCatalog{}}},
		{name: "factory arity conflict", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", Catalog: factoryCatalog{factory: FactorySpec{Language: basetypes.LanguageGo, PackagePath: "example/client", ReturnType: "Client", ArgCount: &one}, factoryOK: true, methodOK: true}}},
		{name: "method miss", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", Catalog: factoryCatalog{factory: validCatalog.factory, factoryOK: true}}},
		{name: "method arity conflict", request: FactoryReceiverRequest{Bindings: []FactoryBindingFact{valid}, MethodName: "Send", CallArity: &zero, Catalog: validCatalog}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := InferFactoryReceiver(test.request)
			if got.ReceiverType != test.wantType || got.PackagePath != test.wantPath {
				t.Fatalf("InferFactoryReceiver() = %#v, want type %q path %q", got, test.wantType, test.wantPath)
			}
		})
	}
}
