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
			got, found := receiverCatalogReturnType(nil, node, binding)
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
			if got, found := receiverCatalogReturnType(nil, n, b); got != "" || found {
				t.Fatalf("unexpected catalog authority: %q, %v", got, found)
			}
		})
	}
	if got, found := receiverCatalogReturnType(nil, nil, nil); got != "" || found {
		t.Fatal("nil input acquired a return type")
	}
}

func TestReceiverCatalogReturnTypeSeparatesTypeFromCandidateContentFlow(t *testing.T) {
	callee := &basetypes.Node{Kind: basetypes.KindFunction, Language: basetypes.LanguagePython, PkgName: "httpx", Name: "Client",
		ModuleClass: basetypes.ModuleDependency, DeclarationOrigin: basetypes.DeclarationSynthetic, ResolutionState: basetypes.ResolutionExternal}
	callee.InitNodeID()
	binding := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: callee.ID,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate, basetypes.MetaReturnsToCall: true}}
	if got, found := receiverCatalogReturnType(nil, callee, binding); !found || got != "httpx.Client" {
		t.Fatalf("candidate call return type = (%q, %v), want (httpx.Client, true)", got, found)
	}
	delete(binding.Meta, basetypes.MetaReturnsToCall)
	if got, found := receiverCatalogReturnType(nil, callee, binding); found || got != "" {
		t.Fatalf("candidate content binding without call identity acquired type (%q, %v)", got, found)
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

func TestReceiverNodeTypeUsesExactCallTypeBeforeCandidateContentFlow(t *testing.T) {
	callee := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Client", PkgName: "httpx", Language: basetypes.LanguagePython,
		ModuleClass: basetypes.ModuleDependency, DeclarationOrigin: basetypes.DeclarationSynthetic, ResolutionState: basetypes.ResolutionExternal}
	callee.InitNodeID()
	local := &basetypes.Node{Kind: basetypes.KindVariable, Name: "client", PkgName: "app", Language: basetypes.LanguagePython, ScopeID: "httpx-return-scope"}
	local.InitNodeID()
	unknown := &basetypes.Node{Kind: basetypes.KindVariable, Name: "hooks", PkgName: "app", Language: basetypes.LanguagePython, ScopeID: local.ScopeID}
	unknown.InitNodeID()
	flow := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: unknown.ID, To: local.ID,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate}}
	binding := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: callee.ID, To: local.ID,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate, basetypes.MetaReturnsToCall: true, basetypes.MetaReturnPosition: 0}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{callee.ID: callee, local.ID: local, unknown.ID: unknown},
		inEdgesByNode: map[string][]*basetypes.Edge{local.ID: {flow, binding}}}
	if got := (&Resolver{}).receiverNodeType(ctx, local, map[string]bool{}); got != "httpx.Client" {
		t.Fatalf("exact external call type = %q", got)
	}
	ctx.inEdgesByNode[local.ID] = []*basetypes.Edge{flow}
	if got := (&Resolver{}).receiverNodeType(ctx, local, map[string]bool{}); got != "" {
		t.Fatalf("candidate content flow alone acquired receiver type %q", got)
	}
}

func TestReceiverNodeTypeUsesCatalogContextManagerReturnType(t *testing.T) {
	callee := &basetypes.Node{Kind: basetypes.KindFunction, Name: "AsyncClient", PkgName: "httpx", Language: basetypes.LanguagePython,
		ModuleClass: basetypes.ModuleDependency, DeclarationOrigin: basetypes.DeclarationSynthetic, ResolutionState: basetypes.ResolutionExternal}
	callee.InitNodeID()
	manager := &basetypes.Node{Kind: basetypes.KindLocal, Name: "manager", FilePath: "main.py", Language: basetypes.LanguagePython, ScopeID: "context-manager-scope", StartLine: 4}
	manager.InitNodeID()
	client := &basetypes.Node{Kind: basetypes.KindLocal, Name: "client", FilePath: "main.py", Language: basetypes.LanguagePython, ScopeID: manager.ScopeID, StartLine: 4}
	client.InitNodeID()
	hooks := &basetypes.Node{Kind: basetypes.KindParam, Name: "hooks", FilePath: "main.py", Language: basetypes.LanguagePython, ScopeID: manager.ScopeID, StartLine: 3}
	hooks.InitNodeID()
	callResult := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: callee.ID, To: manager.ID,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate, basetypes.MetaReturnsToCall: true, basetypes.MetaReturnPosition: 0}}
	hookFlow := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: hooks.ID, To: manager.ID,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate}}
	contextBinding := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: manager.ID, To: client.ID,
		Meta: map[string]any{basetypes.MetaValueProof: basetypes.ValueProofCandidate}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{callee.ID: callee, manager.ID: manager, client.ID: client, hooks.ID: hooks},
		inEdgesByNode: map[string][]*basetypes.Edge{manager.ID: {hookFlow, callResult}, client.ID: {contextBinding}}}
	if got := (&Resolver{}).receiverNodeType(ctx, client, map[string]bool{}); got != "httpx.AsyncClient" {
		t.Fatalf("entered context manager receiver type = %q", got)
	}
	if !basetypes.IsCandidateValueEdge(contextBinding) {
		t.Fatal("context-manager inference upgraded candidate content flow")
	}
}
