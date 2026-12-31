package calltarget

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// legacyLexicalLookupH25 freezes the complete lookup implementation before local target reuse.
func legacyLexicalLookupH25(ctx *ResolverContext, call *basetypes.Edge, name string) basetypes.LexicalLookup {
	unknown := basetypes.LexicalLookup{State: basetypes.LexicalUnknown}
	if ctx == nil || call == nil || ctx.lexical == nil {
		return unknown
	}
	caller := ctx.nodeByID[call.From]
	if caller == nil {
		return unknown
	}
	index := ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(call.SourceFile)}]
	if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
		name = local
	}
	if local, ok := call.Meta[basetypes.MetaImportLocalName].(string); ok && local != "" {
		name = local
	}
	at := basetypes.LexicalPosition{Line: call.Line, Column: call.SourceCol}
	result := index.Lookup(name, at)
	if edgeLanguage(call) == basetypes.LanguageCSharp {
		if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
			result = index.Lookup(local, at)
		}
	}
	if edgeLanguage(call) == basetypes.LanguageRust || edgeLanguage(call) == basetypes.LanguagePHP || edgeLanguage(call) == basetypes.LanguageC || edgeLanguage(call) == basetypes.LanguageCpp {
		if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
			name = local
		}
		namespace, _ := call.Meta[basetypes.MetaLexicalNamespace].(string)
		result = index.LookupNamespace(name, namespace, at)
	}
	if edgeLanguage(call) == basetypes.LanguageJava {
		namespace := basetypes.LexicalNamespaceMethod
		if selected, ok := call.Meta[basetypes.MetaLexicalNamespace].(string); ok && selected != "" {
			namespace = selected
			if local, ok := call.Meta[basetypes.MetaLexicalName].(string); ok && local != "" {
				name = local
			}
		}
		if basetypes.ToNodeFromID(call.To).NodeKind == basetypes.KindType {
			namespace = basetypes.LexicalNamespaceType
		}
		result = index.LookupNamespace(name, namespace, at)
	}
	pkg := ctx.lexical.packages[lexicalPackageIdentity(caller.ScopeID, call.SourceFile, caller.PkgName, edgeLanguage(call))]
	return pkg.Lookup(name, edgeLanguage(call), result)
}

type lexicalLookupFixtureH25 struct {
	ctx  *ResolverContext
	call *basetypes.Edge
}

// lexicalLookupIndexH25 builds actual lexical indexes with local and package declaration scopes.
func lexicalLookupIndexH25(t testing.TB, bindings []basetypes.LexicalBindingFact, mode string) *lexical.Index {
	t.Helper()
	start, end := basetypes.LexicalPosition{Line: 1, Column: 1}, basetypes.LexicalPosition{Line: 100, Column: 1}
	builder := lexical.NewBuilder(start, end)
	builder.AddScope(1, basetypes.LexicalPackage, start, end)
	builder.AddScope(2, basetypes.LexicalBlock, start, end)
	builder.AddScope(3, basetypes.LexicalFunction, basetypes.LexicalPosition{Line: 40, Column: 1}, basetypes.LexicalPosition{Line: 80, Column: 1})
	builder.Snapshot.Bindings = bindings
	builder.Snapshot.Scopes[3].Dynamic = mode == "dynamic"
	builder.Snapshot.Scopes[3].Deferred = mode == "deferred"
	builder.Snapshot.Complete = mode != "incomplete"
	index, err := lexical.New(builder.Snapshot)
	require.NoError(t, err)
	return index
}

// newLexicalLookupFixtureH25 supplies isolated real indexes without storage or provider callbacks.
func newLexicalLookupFixtureH25(t testing.TB, language, mode string) lexicalLookupFixtureH25 {
	t.Helper()
	caller := &basetypes.Node{Name: "Caller", Kind: basetypes.KindFunction, Language: language, ScopeID: "scope", FilePath: "src/caller.go", PkgName: "demo", Meta: map[string]any{"unchanged": []any{"node", 1}}}
	caller.ID = (basetypes.ToNode{Name: caller.Name, NodeKind: caller.Kind, Language: language, ScopeID: caller.ScopeID, FilePath: caller.FilePath, IsResolved: true}).InitToNodeID()
	at := basetypes.LexicalPosition{Line: 42, Column: 2}
	bindings := make([]basetypes.LexicalBindingFact, 0, 10)
	for _, name := range []string{"plain", "local", "imported"} {
		bindings = append(bindings, basetypes.LexicalBindingFact{Name: name, ScopeID: 4, Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true, AdditionalDeclarations: []basetypes.LexicalPosition{{Line: 43, Column: 2}}})
		bindings = append(bindings, basetypes.LexicalBindingFact{Name: name, Namespace: basetypes.LexicalNamespaceValue, ScopeID: 4, Kind: basetypes.LexicalParameter, Declaration: at, VisibleFrom: at, InitializedAt: &at})
	}
	for _, slot := range []struct{ namespace, kind string }{{basetypes.LexicalNamespaceMethod, basetypes.LexicalFunction}, {basetypes.LexicalNamespaceType, basetypes.LexicalType}} {
		bindings = append(bindings, basetypes.LexicalBindingFact{Name: "plain", Namespace: slot.namespace, ScopeID: 4, Kind: slot.kind, Declaration: at, VisibleFrom: at, InitializedAt: &at})
	}
	late := basetypes.LexicalPosition{Line: 60, Column: 2}
	bindings = append(bindings, basetypes.LexicalBindingFact{Name: "late", ScopeID: 4, Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &late})
	index := lexicalLookupIndexH25(t, bindings, mode)
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, lexical: &lexicalContext{files: map[importBindingFileKey]*lexical.Index{{scopeID: caller.ScopeID, filePath: caller.FilePath}: index}, packages: make(map[lexicalPackageKey]*lexicalPackage)}}
	ctx.addLexicalPackageFile(caller, index)
	sibling := *caller
	sibling.FilePath = "src/sibling.go"
	packageBinding := packageTestBinding()
	packageBinding.Name = "packageOnly"
	ctx.addLexicalPackageFile(&sibling, lexicalLookupIndexH25(t, []basetypes.LexicalBindingFact{packageBinding}, ""))
	call := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "plain", NodeKind: basetypes.KindFunction, Language: language}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: " src\\caller.go ", Line: 50, SourceCol: 3, Vias: []string{"unchanged"}, Meta: map[string]any{"unchanged": map[string]any{"value": "edge"}}}
	return lexicalLookupFixtureH25{ctx: ctx, call: call}
}

// assertLexicalLookupH25 compares complete results and checks all fixture state remains unchanged.
func assertLexicalLookupH25(t *testing.T, fixture, pristine lexicalLookupFixtureH25, name string) basetypes.LexicalLookup {
	t.Helper()
	before := graph_store.CloneEdge(fixture.call)
	caller := fixture.ctx.nodeByID[fixture.call.From]
	index := fixture.ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(fixture.call.SourceFile)}]
	want := legacyLexicalLookupH25(fixture.ctx, fixture.call, name)
	got := lexicalLookup(fixture.ctx, fixture.call, name)
	require.Equal(t, want, got)
	require.Equal(t, before, fixture.call)
	require.Equal(t, pristine.ctx, fixture.ctx)
	require.Same(t, caller, fixture.ctx.nodeByID[fixture.call.From])
	if index != nil {
		require.Same(t, index, fixture.ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(fixture.call.SourceFile)}])
	}
	return got
}

// TestLexicalLookupTargetLanguages preserves all language routes and complete lookup state.
func TestLexicalLookupTargetLanguages(t *testing.T) {
	for _, language := range []string{basetypes.LanguageGo, basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageRust, basetypes.LanguagePHP, basetypes.LanguageC, basetypes.LanguageCpp, basetypes.LanguageKotlin, "unsupported", ""} {
		t.Run(language, func(t *testing.T) {
			fixture := newLexicalLookupFixtureH25(t, language, "")
			pristine := newLexicalLookupFixtureH25(t, language, "")
			got := assertLexicalLookupH25(t, fixture, pristine, "plain")
			require.Equal(t, basetypes.LexicalBound, got.State)
			kind := basetypes.LexicalVariable
			if language == basetypes.LanguageJava {
				kind = basetypes.LexicalFunction
			}
			require.Equal(t, kind, got.Binding.Kind)
		})
	}
	for _, mode := range []string{"dynamic", "deferred", "incomplete"} {
		t.Run(mode, func(t *testing.T) {
			assertLexicalLookupH25(t, newLexicalLookupFixtureH25(t, basetypes.LanguageGo, mode), newLexicalLookupFixtureH25(t, basetypes.LanguageGo, mode), "plain")
		})
	}
}

// TestLexicalLookupTargetGuards preserves missing-context and missing-index behavior.
func TestLexicalLookupTargetGuards(t *testing.T) {
	for _, mode := range []string{"nil context", "nil call", "nil lexical", "nil caller", "nil nodes", "nil index", "empty source", "unknown position"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newLexicalLookupFixtureH25(t, basetypes.LanguageGo, "")
			switch mode {
			case "nil context":
				fixture.ctx = nil
			case "nil call":
				fixture.call = nil
			case "nil lexical":
				fixture.ctx.lexical = nil
			case "nil caller":
				fixture.call.From = "missing"
			case "nil nodes":
				fixture.ctx.nodeByID = nil
			case "nil index":
				fixture.ctx.lexical.files = nil
			case "empty source":
				fixture.call.SourceFile = ""
			case "unknown position":
				fixture.call.SourceCol = 0
			}
			before := graph_store.CloneEdge(fixture.call)
			want := legacyLexicalLookupH25(fixture.ctx, fixture.call, "plain")
			require.Equal(t, want, lexicalLookup(fixture.ctx, fixture.call, "plain"))
			require.Equal(t, basetypes.LexicalUnknown, want.State)
			require.Equal(t, before, fixture.call)
			switch mode {
			case "nil context", "nil call", "nil lexical", "nil caller", "nil nodes":
				var result basetypes.LexicalLookup
				allocations := testing.AllocsPerRun(5, func() { result = lexicalLookup(fixture.ctx, fixture.call, "plain") })
				require.Zero(t, allocations, "early guards must not allocate a decoded target")
				runtime.KeepAlive(result)
			}
		})
	}
}

// TestLexicalLookupTargetNames preserves language-specific local/import precedence and namespaces.
func TestLexicalLookupTargetNames(t *testing.T) {
	for _, language := range []string{basetypes.LanguageGo, basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageRust, basetypes.LanguagePHP, basetypes.LanguageC, basetypes.LanguageCpp} {
		t.Run(language, func(t *testing.T) {
			fixture, pristine := newLexicalLookupFixtureH25(t, language, ""), newLexicalLookupFixtureH25(t, language, "")
			fixture.call.Meta[basetypes.MetaLexicalName] = "local"
			fixture.call.Meta[basetypes.MetaImportLocalName] = "imported"
			fixture.call.Meta[basetypes.MetaLexicalNamespace] = basetypes.LexicalNamespaceValue
			got := assertLexicalLookupH25(t, fixture, pristine, "ignored")
			name := "local"
			if language == basetypes.LanguageGo {
				name = "imported"
			}
			require.Equal(t, basetypes.LexicalBound, got.State)
			require.Equal(t, name, got.Binding.Name)
		})
	}
	fixture, pristine := newLexicalLookupFixtureH25(t, basetypes.LanguageJava, ""), newLexicalLookupFixtureH25(t, basetypes.LanguageJava, "")
	fixture.call.Meta[basetypes.MetaLexicalNamespace] = basetypes.LexicalNamespaceValue
	fixture.call.To = (basetypes.ToNode{Name: "plain", NodeKind: basetypes.KindType, Language: basetypes.LanguageJava}).InitToNodeID()
	got := assertLexicalLookupH25(t, fixture, pristine, "plain")
	require.Equal(t, basetypes.LexicalType, got.Binding.Kind)
}

// TestLexicalLookupTargetBytesAndFreshness covers malformed IDs and target changes between calls.
func TestLexicalLookupTargetBytesAndFreshness(t *testing.T) {
	fixture, pristine := newLexicalLookupFixtureH25(t, basetypes.LanguageGo, ""), newLexicalLookupFixtureH25(t, basetypes.LanguageGo, "")
	for _, target := range []string{
		"", "opaque", "NODE::invalid", "UNRS::invalid",
		(basetypes.ToNode{Name: "escaped[%]", FilePath: "x[y]%.go", Language: basetypes.LanguageGo, NodeKind: basetypes.KindFunction}).InitToNodeID(),
		(basetypes.ToNode{Name: "plain", Language: basetypes.LanguageJava}).InitToNodeID(),
		(basetypes.ToNode{Name: "plain", Language: basetypes.LanguageJava, NodeKind: basetypes.KindFunction}).InitToNodeID(),
		(basetypes.ToNode{Name: "plain", Language: basetypes.LanguageGo, NodeKind: basetypes.KindFunction, IsResolved: true}).InitToNodeID(),
	} {
		fixture.call.To = target
		got := assertLexicalLookupH25(t, fixture, pristine, "plain")
		require.Equal(t, basetypes.LexicalBound, got.State)
		kind := basetypes.LexicalVariable
		if basetypes.ToNodeFromID(target).Language == basetypes.LanguageJava {
			kind = basetypes.LexicalFunction
		}
		require.Equal(t, kind, got.Binding.Kind)
	}
}

// TestLexicalLookupTargetPackages checks real package fallback and file-local initialization.
func TestLexicalLookupTargetPackages(t *testing.T) {
	for _, language := range []string{basetypes.LanguageGo, basetypes.LanguageKotlin} {
		t.Run(language, func(t *testing.T) {
			fixture, pristine := newLexicalLookupFixtureH25(t, language, ""), newLexicalLookupFixtureH25(t, language, "")
			fixture.call.SourceFile = "src/caller.go"
			got := assertLexicalLookupH25(t, fixture, pristine, "packageOnly")
			require.Equal(t, basetypes.LexicalBound, got.State)
			require.Equal(t, "packageOnly", got.Binding.Name)
			require.Equal(t, basetypes.LexicalFunction, got.Binding.Kind)
			got = assertLexicalLookupH25(t, fixture, pristine, "late")
			require.Equal(t, basetypes.LexicalUninitialized, got.State)
		})
	}
}

// BenchmarkLexicalLookupTarget compares full old/new lookup with decoding inside each iteration.
func BenchmarkLexicalLookupTarget(b *testing.B) {
	for _, language := range []string{basetypes.LanguageGo, basetypes.LanguageJava, basetypes.LanguageCSharp, basetypes.LanguageRust, basetypes.LanguagePHP, basetypes.LanguageC, basetypes.LanguageCpp} {
		fixture := newLexicalLookupFixtureH25(b, language, "")
		for _, implementation := range []struct {
			name string
			run  func(*ResolverContext, *basetypes.Edge, string) basetypes.LexicalLookup
		}{{"old", legacyLexicalLookupH25}, {"local-target", lexicalLookup}} {
			b.Run(language+"/"+implementation.name, func(b *testing.B) {
				b.ReportAllocs()
				var result basetypes.LexicalLookup
				for range b.N {
					result = implementation.run(fixture.ctx, fixture.call, "plain")
				}
				runtime.KeepAlive(result)
			})
		}
	}
}
