package buildidentity

import (
	"errors"
	"testing"
)

func TestProviderFuncNormalizesIdentity(t *testing.T) {
	expected := errors.New("provider failed")
	provider := ProviderFunc(func(request Request) (Identity, error) {
		if request.Language != "csharp" || request.ProjectID != "service" {
			t.Fatalf("request = %+v", request)
		}
		return Identity{AssemblyID: "  assembly  ", CompilationModuleID: " compilation "}, nil
	})
	identity, err := provider.Resolve(Request{Language: "csharp", ProjectID: "service"})
	if err != nil {
		t.Fatal(err)
	}
	identity = identity.Normalize()
	if identity.AssemblyID != "assembly" || identity.CompilationModuleID != "compilation" {
		t.Fatalf("identity = %+v", identity)
	}
	if _, err := ProviderFunc(func(Request) (Identity, error) { return Identity{}, expected }).Resolve(Request{}); !errors.Is(err, expected) {
		t.Fatalf("error = %v", err)
	}
	identity, err = ProviderFunc(nil).Resolve(Request{})
	if err != nil || identity != (Identity{}) {
		t.Fatalf("nil provider result = %+v, %v", identity, err)
	}
}
