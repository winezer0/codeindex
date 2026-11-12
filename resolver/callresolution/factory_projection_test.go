package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestFactoryResultProjection requires actual success and await evidence before receiver promotion.
func TestFactoryResultProjection(t *testing.T) {
	for _, projection := range []string{basetypes.ContentProjectionSuccess, basetypes.ContentProjectionAwaitedSuccess, "unknown"} {
		t.Run(projection, func(t *testing.T) {
			catalog := factoryCatalog{factory: FactorySpec{Language: basetypes.LanguageRust, PackagePath: "client", ReturnTypes: []string{"Result<Response, Error>"}, ResultProjection: projection}, factoryOK: true, methodOK: true}
			for _, evidence := range []struct{ awaited, succeeded bool }{{false, false}, {true, false}, {false, true}, {true, true}} {
				binding := FactoryBindingFact{Identity: "value", Line: 1, Awaited: evidence.awaited, Succeeded: evidence.succeeded, Callee: FactoryCallee{Language: basetypes.LanguageRust, PackagePath: "client", Name: "get"}}
				got := InferFactoryReceiver(FactoryReceiverRequest{Bindings: []FactoryBindingFact{binding}, MethodName: "text", Catalog: catalog})
				want := FactoryReceiverResult{}
				if basetypes.ContentResultProjectionSatisfied(projection, evidence.awaited, evidence.succeeded) {
					want = FactoryReceiverResult{ReceiverType: "Response", PackagePath: "client"}
				}
				if got != want {
					t.Errorf("awaited=%t succeeded=%t: got %+v, want %+v", evidence.awaited, evidence.succeeded, got, want)
				}
			}
		})
	}
}
