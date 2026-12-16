package calltarget

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestReceiverCatalogReturnType checks real catalog slots and async projections across languages.
func TestReceiverCatalogReturnType(t *testing.T) {
	for _, tc := range []struct {
		name, language, pkg, receiver, method, want string
		slot                                        int
		awaited                                     bool
		found                                       bool
	}{
		{name: "go request", language: basetypes.LanguageGo, pkg: "net/http", method: "NewRequest", want: "net/http.Request", found: true},
		{name: "go second slot", language: basetypes.LanguageGo, pkg: "net/http", method: "NewRequest", slot: 1, found: true},
		{name: "go unknown slot", language: basetypes.LanguageGo, pkg: "net/http", method: "NewRequest", slot: 3, found: true},
		{name: "python response", language: basetypes.LanguagePython, pkg: "requests", method: "get", want: "requests.Response", found: true},
		{name: "typescript awaited", language: basetypes.LanguageTypeScript, pkg: "axios", method: "get", awaited: true, want: "axios.AxiosResponse", found: true},
		{name: "typescript promise", language: basetypes.LanguageTypeScript, pkg: "axios", method: "get", found: true},
		{name: "csharp awaited", language: basetypes.LanguageCSharp, pkg: "System.Net.Http", receiver: "HttpClient", method: "GetAsync", awaited: true, want: "System.Net.Http.HttpResponseMessage", found: true},
		{name: "csharp task", language: basetypes.LanguageCSharp, pkg: "System.Net.Http", receiver: "HttpClient", method: "GetAsync", found: true},
		{name: "unlisted library", language: basetypes.LanguageGo, pkg: "example.org/parser", receiver: "Cursor", method: "Next"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := &basetypes.Node{Language: tc.language, PkgName: tc.pkg, TypeName: tc.receiver, Name: tc.method,
				ModuleClass: basetypes.ModuleDependency, DeclarationOrigin: basetypes.DeclarationSynthetic, ResolutionState: basetypes.ResolutionExternal}
			binding := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: tc.slot, basetypes.MetaCallResultAwaited: tc.awaited}}
			got, found := receiverCatalogReturnType(node, binding)
			if got != tc.want || found != tc.found {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, found, tc.want, tc.found)
			}
		})
	}
}

// TestReceiverCatalogReturnAuthority prevents source homonyms and candidate bindings from acquiring catalog identity.
func TestReceiverCatalogReturnAuthority(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*basetypes.Node, *basetypes.Edge)
	}{
		{"source declaration", func(n *basetypes.Node, _ *basetypes.Edge) { n.DeclarationOrigin = basetypes.DeclarationSource }},
		{"local module", func(n *basetypes.Node, _ *basetypes.Edge) { n.ModuleClass = basetypes.ModuleLocalProject }},
		{"resolved source", func(n *basetypes.Node, _ *basetypes.Edge) { n.ResolutionState = basetypes.ResolutionResolved }},
		{"candidate callee", func(n *basetypes.Node, _ *basetypes.Edge) { n.Meta = map[string]any{basetypes.MetaCandidate: true} }},
		{"candidate binding", func(_ *basetypes.Node, b *basetypes.Edge) {
			b.Meta = map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &basetypes.Node{Language: basetypes.LanguageGo, PkgName: "net/http", Name: "NewRequest",
				ModuleClass: basetypes.ModuleStandardLibrary, DeclarationOrigin: basetypes.DeclarationSynthetic, ResolutionState: basetypes.ResolutionExternal}
			b := &basetypes.Edge{}
			tc.mutate(n, b)
			if got, found := receiverCatalogReturnType(n, b); got != "" || found {
				t.Fatalf("unexpected catalog authority: %q, %v", got, found)
			}
		})
	}
	if got, found := receiverCatalogReturnType(nil, nil); got != "" || found {
		t.Fatal("nil input acquired a return type")
	}
}

// TestReceiverNodeTypeUsesCatalogReturnSlots exercises the production receiver path rather than only the signature adapter.
func TestReceiverNodeTypeUsesCatalogReturnSlots(t *testing.T) {
	callee := &basetypes.Node{Kind: basetypes.KindFunction, Name: "NewRequest", PkgName: "net/http", Language: basetypes.LanguageGo,
		ScopeID: "catalog-return-scope", ModuleClass: basetypes.ModuleStandardLibrary,
		DeclarationOrigin: basetypes.DeclarationSynthetic, ResolutionState: basetypes.ResolutionExternal}
	callee.InitNodeID()
	local := &basetypes.Node{Kind: basetypes.KindVariable, Name: "request", PkgName: "app", Language: basetypes.LanguageGo, ScopeID: callee.ScopeID}
	local.InitNodeID()
	binding := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: callee.ID, To: local.ID, Meta: map[string]any{basetypes.MetaReturnPosition: 0}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{callee.ID: callee, local.ID: local},
		inEdgesByNode: map[string][]*basetypes.Edge{local.ID: {binding}}}
	resolver := &Resolver{}
	if got := resolver.receiverNodeType(ctx, local, map[string]bool{}); got != "net/http.Request" {
		t.Fatalf("primary slot=%q", got)
	}
	binding.Meta[basetypes.MetaReturnPosition] = 1
	if got := resolver.receiverNodeType(ctx, local, map[string]bool{}); got != "" {
		t.Fatalf("error slot borrowed primary type: %q", got)
	}
	binding.Meta[basetypes.MetaReturnPosition] = 0
	binding.Meta[basetypes.MetaCandidate] = true
	if got := resolver.receiverNodeType(ctx, local, map[string]bool{}); got != "" {
		t.Fatalf("candidate slot became authoritative: %q", got)
	}
}
