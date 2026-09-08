package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

type factoryCatalog struct {
	factory   FactorySpec
	method    FactoryMethodSpec
	factoryOK bool
	methodOK  bool
}

func (catalog factoryCatalog) LookupFactory(_, _, _ string) (FactorySpec, bool) {
	return catalog.factory, catalog.factoryOK
}

func (catalog factoryCatalog) LookupMethod(_, _, _, _ string) (FactoryMethodSpec, bool) {
	return catalog.method, catalog.methodOK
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
	tests := []struct {
		name     string
		request  FactoryReceiverRequest
		wantType string
		wantPath string
	}{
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
