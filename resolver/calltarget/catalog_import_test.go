package calltarget

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestCatalogReceiverImportIdentity preserves namespace and source-shadowing boundaries.
func TestCatalogReceiverImportIdentity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		imports []string
		shadow  bool
		want    string
	}{
		{"exact namespace", []string{"System.Net.Http", "RestSharp"}, false, "RestSharp"},
		{"duplicate namespace", []string{"RestSharp", "RestSharp"}, false, "RestSharp"},
		{"unknown namespace", []string{"Other.RestSharp"}, false, ""},
		{"missing import", nil, false, ""},
		{"source shadows catalog", []string{"RestSharp"}, true, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", ScopeID: "scope", PkgName: "App", FilePath: "main.cs", Language: basetypes.LanguageCSharp}
			call := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.cs", To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "ExecuteAsync", Language: basetypes.LanguageCSharp}.InitToNodeID()}
			key := importBindingFileKey{scopeID: "scope", filePath: "main.cs"}
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, nodesByName: make(map[string][]*basetypes.Node), bindingsByFile: make(map[importBindingFileKey][]graph_store.ImportBinding)}
			for _, path := range test.imports {
				ctx.bindingsByFile[key] = append(ctx.bindingsByFile[key], graph_store.ImportBinding{FilePath: "main.cs", ImportPath: path})
			}
			if test.shadow {
				ctx.nodesByName["RestClient"] = []*basetypes.Node{{ID: "source", Name: "RestClient", Kind: basetypes.KindType, ScopeID: "scope", PkgName: "App", FilePath: "main.cs", Language: basetypes.LanguageCSharp}}
			}
			if got := New(graph_memory.New()).inferReceiverImportPath(ctx, call, "RestClient", "ExecuteAsync"); got != test.want {
				t.Fatalf("inferReceiverImportPath() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestImportedNestedJVMReceiverUsesUniqueCatalogMethod(t *testing.T) {
	for _, language := range []string{basetypes.LanguageJava, basetypes.LanguageKotlin} {
		spec, ok := lookupReceiverAPIByPath(language, "okhttp3", "Builder", "url")
		if !ok {
			t.Fatalf("nested receiver API not found for %s", language)
		}
		if spec.packagePath != "okhttp3.Request" || spec.receiverType != "Builder" || spec.name != "url" {
			t.Fatalf("unexpected nested receiver spec for %s: %+v", language, spec)
		}
	}
	if _, ok := lookupReceiverAPIByPath(basetypes.LanguageJava, "unrelated", "Builder", "url"); ok {
		t.Fatal("an unrelated imported namespace must not resolve a nested receiver")
	}
}
