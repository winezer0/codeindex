package incremental

import (
	"context"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestUnnamedPackageDependentsRequiresUnitIdentity verifies unnamed namespace isolation.
func TestUnnamedPackageDependentsRequiresUnitIdentity(t *testing.T) {
	g := unnamedNamespaceReader{nodes: []*basetypes.Node{
		{ID: "changed", Kind: basetypes.KindFunction, FilePath: "Local.kt", ScopeID: "scope", UnitID: "namespace", Language: basetypes.LanguageKotlin},
		{ID: "caller", Kind: basetypes.KindFunction, FilePath: "Caller.kt", ScopeID: "scope", UnitID: "namespace", Language: basetypes.LanguageKotlin},
		{ID: "other namespace", Kind: basetypes.KindFunction, FilePath: "Other.kt", ScopeID: "scope", UnitID: "other", Language: basetypes.LanguageKotlin},
		{ID: "unknown namespace", Kind: basetypes.KindFunction, FilePath: "Unknown.kt", ScopeID: "scope", Language: basetypes.LanguageKotlin},
		{ID: "other scope", Kind: basetypes.KindFunction, FilePath: "Elsewhere.kt", ScopeID: "other", UnitID: "namespace", Language: basetypes.LanguageKotlin},
	}}
	got, err := PackageDependents(t.Context(), g, []string{"Local.kt"}, graph_store.NodeQuery{})
	want := map[string][]string{"Local.kt": {"Caller.kt"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("dependents=%#v err=%v, want %#v", got, err, want)
	}
}

type unnamedNamespaceReader struct {
	graph_store.ContextReader
	nodes []*basetypes.Node
}

// QueryNodesContext exposes isolated package facts without a persistence fixture.
func (r unnamedNamespaceReader) QueryNodesContext(context.Context, graph_store.NodeQuery) ([]*basetypes.Node, error) {
	return r.nodes, nil
}
