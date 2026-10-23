package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestRustModuleFunctionRejectsUnprovenBindings keeps qualified paths within exact units.
func TestRustModuleFunctionRejectsUnprovenBindings(t *testing.T) {
	for _, mode := range []string{"exact", "root qualified", "unresolved unit", "named import", "other module", "other namespace", "unknown slot", "ambiguous", "method", "private", "unqualified"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "main", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
			function := builtinBoundaryNode(t, "run", "alpha.rs", basetypes.LanguageRust, basetypes.KindFunction)
			function.UnitID = "alpha"
			function.Meta = map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}
			if mode == "method" {
				function.Kind, function.TypeName = basetypes.KindMethod, "Alpha"
				function.ID = ""
				function.InitNodeID()
			}
			if mode == "private" {
				function.Meta[basetypes.MetaVisibility] = basetypes.VisibilityPrivate
				function.AccessScopes = []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeFile, Identity: "alpha.rs", Origin: basetypes.AccessScopeOriginDeclaration}}
				function.AccessScopeState = basetypes.AccessScopeStateComplete
			}
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, function}, nil))
			if mode == "ambiguous" {
				second := builtinBoundaryNode(t, "run", "other.rs", basetypes.LanguageRust, basetypes.KindFunction)
				second.UnitID, second.Meta = "alpha", map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}
				require.NoError(t, store.AddNodeContext(t.Context(), second))
			}
			at := basetypes.LexicalPosition{Line: 1, Column: 5}
			fact := basetypes.LexicalBindingFact{Name: "alpha", Kind: basetypes.LexicalType, Namespace: basetypes.LexicalNamespaceType, TypeName: "alpha", Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}
			if mode == "other namespace" {
				fact.Namespace = basetypes.LexicalNamespaceValue
			}
			if mode == "unknown slot" {
				fact.InitializedAt = nil
			}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			binding := graph_store.ImportBinding{Language: basetypes.LanguageRust, LocalName: "alpha", ImportPath: "alpha", BindingKind: basetypes.ImportBindingKindNamespace, TargetUnitID: "alpha", ResolutionState: basetypes.ResolutionResolved}
			if mode == "unresolved unit" {
				binding.TargetUnitID = ""
			}
			if mode == "named import" {
				binding.BindingKind = basetypes.ImportBindingKindNamed
			}
			if mode == "other module" {
				binding.LocalName, binding.ImportPath = "beta", "beta"
			}
			ctx.bindingsByFile[importBindingFileKey{scopeID: caller.ScopeID, filePath: caller.FilePath}] = []graph_store.ImportBinding{binding}
			path := "alpha::run"
			if mode == "unqualified" {
				path = "run"
			}
			if mode == "root qualified" {
				path = "crate::alpha::run"
			}
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "run", TypeName: "alpha", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageRust}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaRustPath: path, basetypes.MetaLexicalName: "alpha", basetypes.MetaLexicalNamespace: basetypes.LexicalNamespaceType, basetypes.MetaReceiverType: "alpha"}}
			if mode == "exact" || mode == "root qualified" {
				require.Equal(t, function, rustModuleFunction(ctx, edge, "run"))
			} else {
				require.Nil(t, rustModuleFunction(ctx, edge, "run"))
			}
		})
	}
}

// TestRustMissingEvidenceCannotProveReceiver guards incomplete resolver snapshots.
func TestRustMissingEvidenceCannotProveReceiver(t *testing.T) {
	require.True(t, rustAmbiguousReceiver(nil, nil, "Client"))
	require.True(t, rustAmbiguousReceiver(&ResolverContext{}, &basetypes.Edge{}, "Client"))
	require.True(t, rustGenericReceiver(nil, nil, basetypes.LexicalBindingFact{}))
	require.True(t, rustGenericReceiver(&ResolverContext{lexical: &lexicalContext{}}, &basetypes.Edge{}, basetypes.LexicalBindingFact{}))
	matched, applicable := rustLexicalCandidate(nil, &basetypes.Edge{}, &basetypes.Node{})
	require.False(t, matched)
	require.False(t, applicable)
	require.False(t, rustLexicalBlocked(nil, &basetypes.Edge{}, "hit"))
}

// TestRustReceiverUsesExactImportedUnit rejects namesakes from unrelated modules.
func TestRustReceiverUsesExactImportedUnit(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", ScopeID: "scope", FilePath: "caller.rs"}
	method := &basetypes.Node{ID: "alpha-hit", Name: "hit", ScopeID: "scope", UnitID: "types"}
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Language: basetypes.LanguageRust}).ToNodeID()}
	ctx := &ResolverContext{
		nodeByID:           map[string]*basetypes.Node{caller.ID: caller},
		bindingsByFile:     map[importBindingFileKey][]graph_store.ImportBinding{{scopeID: "scope", filePath: "caller.rs"}: {{Language: basetypes.LanguageRust, ImportPath: "crate::types", ImportedName: "Alpha", TargetUnitID: "types"}}},
		nodesByUnitAndName: map[string][]*basetypes.Node{"types\x00hit": {method}},
	}
	matched, applicable := rustReceiverImportScopeMatches(ctx, edge, method, "crate::types::Alpha")
	require.True(t, matched)
	require.True(t, applicable)
	for _, receiver := range []string{"crate::other::Alpha", "crate::types::Beta"} {
		matched, applicable = rustReceiverImportScopeMatches(ctx, edge, method, receiver)
		require.False(t, matched)
		require.True(t, applicable)
	}
	wrong := *method
	wrong.ID = "other-hit"
	matched, _ = rustReceiverImportScopeMatches(ctx, edge, &wrong, "crate::types::Alpha")
	require.False(t, matched)
	matched, applicable = rustReceiverImportScopeMatches(ctx, edge, method, "Alpha")
	require.False(t, matched)
	require.False(t, applicable)
	matched, applicable = rustReceiverImportScopeMatches(nil, edge, method, "crate::types::Alpha")
	require.False(t, matched)
	require.True(t, applicable)
}

// TestRustCallableInitializerIdentity preserves direct closures without selecting namesakes.
func TestRustCallableInitializerIdentity(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "run", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
	closure := builtinBoundaryNode(t, "lambda", "main.rs", basetypes.LanguageRust, basetypes.KindClosure)
	closure.StartLine, closure.StartCol = 2, 12
	identity := basetypes.ToNodeFromID(closure.ID)
	identity.ID = ""
	identity.StartLine, identity.StartCol = 2, 12
	closure.ID = identity.ToNodeID()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, closure}, nil))
	at, initializer := basetypes.LexicalPosition{Line: 2, Column: 5}, basetypes.LexicalPosition{Line: 2, Column: 12}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "action", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at, CallableDeclaration: &initializer, Stable: true}})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: closure.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "action"}}
	require.False(t, rustLexicalBlocked(ctx, edge, "lambda"))
	require.False(t, lexicalBuiltinShadow(ctx, edge, "lambda"))
	require.True(t, lexicalCandidateVisible(ctx, edge, closure))
	wrong := *closure
	wrong.StartCol++
	require.False(t, lexicalCandidateVisible(ctx, edge, &wrong))
	wrong = *closure
	wrong.Kind = basetypes.KindFunction
	require.False(t, lexicalCandidateVisible(ctx, edge, &wrong))
}

func TestRustLexicalNamespacesStayIndependent(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Run", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{
		{Name: "pick", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true},
		{Name: "pick", Namespace: basetypes.LexicalNamespaceMacro, Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true},
	})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "pick", Language: basetypes.LanguageRust, NodeKind: basetypes.KindFunction}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "pick"}}
	require.True(t, lexicalBuiltinShadow(ctx, edge, "pick"))
	edge.Meta[basetypes.MetaLexicalNamespace] = basetypes.LexicalNamespaceMacro
	require.False(t, lexicalBuiltinShadow(ctx, edge, "pick"))
	require.Equal(t, basetypes.LexicalFunction, lexicalLookup(ctx, edge, "pick").Binding.Kind)
	edge.Meta[basetypes.MetaLexicalName] = "missing"
	require.Equal(t, basetypes.LexicalAbsent, lexicalLookup(ctx, edge, "pick").State)
}

func TestRustReceiverGenericAndInitializationBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, typeName            string
		generic, pending, blocked bool
	}{
		{"concrete", "Client", false, false, false},
		{"generic", "Client", true, false, true},
		{"pending", "Client", false, true, true},
		{"untyped", "", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Run", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			at, ready := basetypes.LexicalPosition{Line: 2, Column: 1}, basetypes.LexicalPosition{Line: 2, Column: 1}
			if tc.pending {
				ready.Line = 9
			}
			declaredType := "Client"
			if tc.generic {
				declaredType = ""
			}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{
				{Name: "client", Kind: basetypes.LexicalParameter, TypeName: tc.typeName, Declaration: at, VisibleFrom: at, InitializedAt: &ready, Stable: true},
				{Name: "Client", Namespace: basetypes.LexicalNamespaceType, Kind: basetypes.LexicalType, TypeName: declaredType, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true},
			})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "hit", Language: basetypes.LanguageRust, NodeKind: basetypes.KindMethod}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "client", basetypes.MetaReceiverType: "Client"}}
			require.Equal(t, tc.blocked, lexicalBuiltinShadow(ctx, edge, "hit"))
		})
	}
}

func TestRustExactItemCandidateAndImportEvidence(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "run", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
	chosen := builtinBoundaryNode(t, "pick", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
	chosen.StartLine, chosen.StartCol = 2, 1
	chosen.InitNodeID()
	sibling := builtinBoundaryNode(t, "pick", "other.rs", basetypes.LanguageRust, basetypes.KindFunction)
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, chosen, sibling}, nil))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{
		{Name: "pick", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true},
		{Name: "alias", Kind: basetypes.LexicalImport, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true},
	})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: chosen.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "pick"}}
	require.True(t, lexicalCandidateVisible(ctx, edge, chosen))
	require.False(t, lexicalCandidateVisible(ctx, edge, sibling))
	edge.Meta[basetypes.MetaLexicalName] = "missing"
	require.False(t, lexicalCandidateVisible(ctx, edge, chosen))
	edge.Meta[basetypes.MetaLexicalName] = "alias"
	require.True(t, lexicalBuiltinShadow(ctx, edge, "pick"))
	edge.Meta[basetypes.MetaImportPath] = "crate::other"
	require.False(t, lexicalBuiltinShadow(ctx, edge, "pick"))
	require.True(t, lexicalCandidateVisible(ctx, edge, sibling))
}

func TestRustImportModuleCannotReplaceSelectedReceiver(t *testing.T) {
	for _, receiver := range []string{"Alpha", "crate::types::Alpha"} {
		edge := &basetypes.Edge{To: (basetypes.ToNode{Name: "hit", Language: basetypes.LanguageRust, NodeKind: basetypes.KindMethod}).ToNodeID(), Meta: map[string]any{basetypes.MetaReceiverType: receiver}}
		applyReceiverImportBinding(edge, "Alpha", "crate::types")
		require.Equal(t, receiver, edge.Meta[basetypes.MetaReceiverType])
	}
}

func TestRustHomonymousReceiverTypesCannotSelectImpl(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "run", "main.rs", basetypes.LanguageRust, basetypes.KindFunction)
	first := builtinBoundaryNode(t, "Client", "one.rs", basetypes.LanguageRust, basetypes.KindType)
	second := builtinBoundaryNode(t, "Client", "two.rs", basetypes.LanguageRust, basetypes.KindType)
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, first, second}, nil))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "client", Kind: basetypes.LexicalParameter, TypeName: "crate::one::Client", Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "hit", Language: basetypes.LanguageRust, NodeKind: basetypes.KindMethod}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "client", basetypes.MetaReceiverType: "crate::one::Client"}}
	require.True(t, lexicalBuiltinShadow(ctx, edge, "hit"))
}
