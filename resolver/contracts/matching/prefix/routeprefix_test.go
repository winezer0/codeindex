package prefix

import (
	"testing"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestApplyPrefixesKeepsRouterScopesIsolated verifies receiver-scoped prefixes.
func TestApplyPrefixesKeepsRouterScopesIsolated(t *testing.T) {
	source := []byte(`users = APIRouter(prefix="/users")
admin = APIRouter(prefix="/admin")
@users.get("/{id}")
def user(): pass
@admin.get("/{id}")
def admin_user(): pass`)
	registry := contractmodel.NewRegistry()
	registry.Add(contractmodel.Contract{ID: "users", Type: contractmodel.ContractHTTP, FilePath: "routes.py", Line: 3, Meta: map[string]any{basetypes.MetaPath: "/{p1}", basetypes.MetaMethod: "GET"}})
	registry.Add(contractmodel.Contract{ID: "admin", Type: contractmodel.ContractHTTP, FilePath: "routes.py", Line: 5, Meta: map[string]any{basetypes.MetaPath: "/{p1}", basetypes.MetaMethod: "GET"}})
	prefixes := FastAPIDetector{}.Detect("routes.py", source)
	applyPrefixesToFile(registry, "routes.py", source, prefixes)
	paths := map[string]bool{}
	for _, contract := range registry.ByFile("routes.py") {
		paths[contract.Meta[basetypes.MetaPath].(string)] = true
	}
	if !paths["/users/{p1}"] || !paths["/admin/{p1}"] || len(paths) != 2 {
		t.Fatalf("scoped paths = %#v", paths)
	}
}

// TestApplyPrefixesDoesNotGuessAcrossMultipleRouters rejects ambiguous fallback.
func TestApplyPrefixesDoesNotGuessAcrossMultipleRouters(t *testing.T) {
	registry := contractmodel.NewRegistry()
	registry.Add(contractmodel.Contract{ID: "dynamic", Type: contractmodel.ContractHTTP, FilePath: "routes.py", Line: 1, Meta: map[string]any{basetypes.MetaPath: "/health", basetypes.MetaMethod: "GET"}})
	prefixes := []RouterPrefix{{Name: "users", Prefix: "/users"}, {Name: "admin", Prefix: "/admin"}}
	applyPrefixesToFile(registry, "routes.py", []byte(`register_route()`), prefixes)
	contracts := registry.ByFile("routes.py")
	if got := contracts[0].Meta[basetypes.MetaPath]; got != "/health" {
		t.Fatalf("ambiguous prefix changed path to %v", got)
	}
}
