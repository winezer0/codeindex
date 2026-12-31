package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestCSharpUncertainReceiverCannotConfirm checks the gate before receiver heuristics.
func TestCSharpUncertainReceiverCannotConfirm(t *testing.T) {
	for _, state := range []string{"missing", "uninitialized", "bound"} {
		t.Run(state, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			if state != "missing" {
				at := basetypes.LexicalPosition{Line: 2, Column: 7}
				initialized := basetypes.LexicalPosition{Line: 9, Column: 1}
				if state == "bound" {
					initialized = at
				}
				addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "client", Kind: basetypes.LexicalVariable, TypeName: "Client", Declaration: at, VisibleFrom: at, InitializedAt: &initialized}})
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Send", TypeName: "client", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 8, SourceCol: 1, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaLexicalName: "client"}}
			require.Equal(t, state != "bound", lexicalBuiltinShadow(ctx, edge, "Send"))
			if state != "bound" {
				require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, "Send"))
				require.True(t, basetypes.IsUnresolvedTarget(edge.To))
				require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
				require.Equal(t, "client", edge.Meta[basetypes.MetaLexicalName])
				require.True(t, lexicalBuiltinShadow(ctx, edge, "Send"))
			}
		})
	}
}

// TestCSharpGlobalBoundaryScopeIsolation prevents one project's marker from poisoning another.
func TestCSharpGlobalBoundaryScopeIsolation(t *testing.T) {
	store := newTestStore()
	first := builtinBoundaryNode(t, "First", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	second := *first
	second.Name, second.RepoPrefix = "Second", "other"
	var err error
	second.ScopeID, err = scope.BuildScopeID(second.WorkspaceID, second.RepoPrefix, second.ProjectID)
	require.NoError(t, err)
	second.InitNodeID()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{first, &second}, nil))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	for _, caller := range []*basetypes.Node{first, &second} {
		addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "Pick", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	}
	ctx := mustBuildResolverContext(t, t.Context(), store)
	for _, node := range ctx.nodeByID {
		if node.Kind == basetypes.KindFile && node.ScopeID == first.ScopeID {
			node.Meta[basetypes.MetaGlobalLexicalBoundary] = true
			require.NoError(t, store.AddNodeContext(t.Context(), node))
		}
	}
	ctx = mustBuildResolverContext(t, t.Context(), store)
	for _, caller := range []*basetypes.Node{first, &second} {
		edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Pick", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), SourceFile: caller.FilePath, Line: 3, SourceCol: 1}
		require.Equal(t, caller == first, csharpLexicalBlocked(ctx, edge, "Pick"))
	}
}

// TestCSharpDeclaredReceiverTypes distinguishes concrete types, aliases and generic slots.
func TestCSharpDeclaredReceiverTypes(t *testing.T) {
	for _, tc := range []struct {
		name, kind, typeName   string
		uninitialized, blocked bool
	}{
		{"concrete", basetypes.LexicalType, "Alpha", false, false},
		{"generic", basetypes.LexicalType, "", false, true},
		{"alias", basetypes.LexicalImport, "Library.Alpha", false, false},
		{"uncertain type", basetypes.LexicalType, "Alpha", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
			require.NoError(t, store.AddNodeContext(t.Context(), caller))
			at := basetypes.LexicalPosition{Line: 2, Column: 1}
			typeReady := at
			if tc.uninitialized {
				typeReady.Line = 9
			}
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{
				{Name: "client", Kind: basetypes.LexicalParameter, TypeName: "Alpha", Declaration: at, VisibleFrom: at, InitializedAt: &at},
				{Name: "Alpha", Namespace: basetypes.LexicalNamespaceType, Kind: tc.kind, TypeName: tc.typeName, Declaration: at, VisibleFrom: at, InitializedAt: &typeReady},
			})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Send", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "client"}}
			require.Equal(t, tc.blocked, csharpLexicalBlocked(ctx, edge, "Send"))
		})
	}
}

// TestCSharpSameSpelledTypesRemainUnknown prevents receiver spelling from selecting a sibling type.
func TestCSharpSameSpelledTypesRemainUnknown(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	first := builtinBoundaryNode(t, "Slot", "One.cs", basetypes.LanguageCSharp, basetypes.KindType)
	second := builtinBoundaryNode(t, "Slot", "Two.cs", basetypes.LanguageCSharp, basetypes.KindType)
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, first, second}, nil))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "value", Kind: basetypes.LexicalParameter, TypeName: "Slot", Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Hit", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "value"}}
	require.True(t, csharpLexicalBlocked(ctx, edge, "Hit"))
	delete(ctx.nodesByName, "Slot")
	require.False(t, csharpLexicalBlocked(ctx, edge, "Hit"))
}

// TestCSharpCallableDeclarationIdentity rejects same-name declarations in sibling scopes.
func TestCSharpCallableDeclarationIdentity(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "Caller.cs", basetypes.LanguageCSharp, basetypes.KindMethod)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	at := basetypes.LexicalPosition{Line: 2, Column: 7}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "Pick", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "Pick", Language: basetypes.LanguageCSharp, NodeKind: basetypes.KindMethod}).InitToNodeID(), SourceFile: caller.FilePath, Line: 8, SourceCol: 1}
	for _, tc := range []struct {
		file, declaration string
		want              bool
	}{{"Caller.cs", "2:7", true}, {"Caller.cs", "6:7", false}, {"Other.cs", "2:7", false}} {
		node := &basetypes.Node{FilePath: tc.file, Meta: map[string]any{basetypes.MetaLexicalDeclaration: tc.declaration}}
		require.Equal(t, tc.want, lexicalCandidateVisible(ctx, edge, node))
	}
}
