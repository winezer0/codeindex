package callresolution

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

type fieldFactoryCatalog struct {
	factoryCatalog
	field        FactoryReceiverResult
	found        bool
	expectedType string
}

// LookupField requires the proven factory return type before exposing a declared field.
func (catalog fieldFactoryCatalog) LookupField(_, _, receiver, field string) (FactoryReceiverResult, bool) {
	return catalog.field, catalog.found && receiver == catalog.expectedType && field == "Content"
}

// TestInferFactoryFieldReceiver requires actual await evidence and a complete exact field contract.
func TestInferFactoryFieldReceiver(t *testing.T) {
	base := factoryCatalog{factory: FactorySpec{Language: basetypes.LanguageCSharp, PackagePath: "System.Net.Http", ReturnTypes: []string{"Task"}, AwaitedReturnType: "HttpResponseMessage"},
		factoryOK: true, methodOK: true}
	valid := fieldFactoryCatalog{factoryCatalog: base, field: FactoryReceiverResult{ReceiverType: "HttpContent", PackagePath: "System.Net.Http"}, found: true, expectedType: "HttpResponseMessage"}
	for _, name := range []string{"valid", "unawaited", "unsupported catalog", "unknown field", "missing type", "missing package", "unknown contract"} {
		t.Run(name, func(t *testing.T) {
			catalog := valid
			binding := FactoryBindingFact{Identity: "response", Line: 3, Awaited: true,
				Callee: FactoryCallee{Language: basetypes.LanguageCSharp, PackagePath: "System.Net.Http", Name: "GetAsync", ReceiverType: "HttpClient"}}
			request := FactoryReceiverRequest{FieldName: "Content", Bindings: []FactoryBindingFact{binding}, MethodName: "ReadAsStringAsync", Catalog: catalog}
			switch name {
			case "unawaited":
				request.Bindings[0].Awaited = false
			case "unsupported catalog":
				request.Catalog = base
			case "unknown field":
				request.FieldName = "Other"
			case "missing type":
				catalog.field.ReceiverType = ""
				request.Catalog = catalog
			case "missing package":
				catalog.field.PackagePath = ""
				request.Catalog = catalog
			case "unknown contract":
				catalog.found = false
				request.Catalog = catalog
			}
			got := InferFactoryReceiver(request)
			if name == "valid" {
				require.Equal(t, valid.field, got)
			} else {
				require.Empty(t, got)
			}
		})
	}
}
