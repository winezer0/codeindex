package callresolution

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
)

// TestFactorySignaturesPreserveGapsAndCommonReturns checks both producing and consuming call signatures.
func TestFactorySignaturesPreserveGapsAndCommonReturns(t *testing.T) {
	one, two, three := basetypes.ArityPtr(basetypes.ExactArity(1)), basetypes.ArityPtr(basetypes.ExactArity(2)), basetypes.ArityPtr(basetypes.ExactArity(3))
	for _, tc := range []struct {
		name                      string
		factoryArity, methodArity *basetypes.ArityRange
		want                      FactoryReceiverResult
	}{
		{"selected return", one, one, FactoryReceiverResult{ReceiverType: "Client", PackagePath: "example/client"}},
		{"selected other return", three, three, FactoryReceiverResult{ReceiverType: "Other", PackagePath: "example/client"}},
		{"factory gap", two, one, FactoryReceiverResult{}},
		{"method gap", one, two, FactoryReceiverResult{}},
		{"unknown different returns", nil, one, FactoryReceiverResult{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			catalog := factoryCatalog{factoryOK: true, methodOK: true,
				factory: FactorySpec{Language: basetypes.LanguageGo, PackagePath: "example/client", Signatures: []callshape.Signature{
					{ArgCount: one, ReturnTypes: []string{"Client"}, ContentModel: &basetypes.ContentModel{ID: "client", Version: 1}}, {ArgCount: three, ReturnTypes: []string{"Other"}},
				}}, method: FactoryMethodSpec{Signatures: []callshape.Signature{{ArgCount: one}, {ArgCount: three}}}}
			binding := FactoryBindingFact{Identity: "receiver", Line: 1, Callee: FactoryCallee{
				Language: basetypes.LanguageGo, PackagePath: "example/client", Name: "New", ArgCount: tc.factoryArity}}
			require.Equal(t, tc.want, InferFactoryReceiver(FactoryReceiverRequest{Bindings: []FactoryBindingFact{binding}, MethodName: "Run", CallArity: tc.methodArity, Catalog: catalog}))
		})
	}
}
