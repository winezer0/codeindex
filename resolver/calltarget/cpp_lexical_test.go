package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCppCallableLookupBoundaries keeps lexical identity ahead of names and receiver hints.
func TestCppCallableLookupBoundaries(t *testing.T) {
	for _, mode := range []string{"function", "later declaration", "other token", "variable", "uninitialized", "missing", "receiver", "untyped receiver", "dependent receiver", "namespace alias", "later qualified declaration", "other qualified scope", "value qualifier", "closure", "other closure", "constructor"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			callee := builtinBoundaryNode(t, "choose", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
			callee.StartLine, callee.StartCol, callee.EndLine, callee.EndCol = 2, 5, 2, 20
			callee.Meta = map[string]any{basetypes.MetaLexicalDeclaration: "2:5"}
			at := basetypes.LexicalPosition{Line: 2, Column: 5}
			fact := basetypes.LexicalBindingFact{Name: "choose", Kind: basetypes.LexicalFunction, Declaration: at, VisibleFrom: at, InitializedAt: &at}
			var additional []basetypes.LexicalBindingFact
			meta := map[string]any{basetypes.MetaLexicalName: "choose"}
			switch mode {
			case "later declaration":
				fact.VisibleFrom = basetypes.LexicalPosition{Line: 5, Column: 1}
			case "other token":
				fact.Declaration.Column++
			case "variable":
				fact.Kind = basetypes.LexicalVariable
			case "uninitialized":
				fact.InitializedAt = nil
			case "receiver", "untyped receiver", "dependent receiver":
				callee.Kind, callee.TypeName = basetypes.KindMethod, "Alpha"
				additional = append(additional, fact)
				fact.Name, fact.Kind, fact.TypeName = "client", basetypes.LexicalParameter, "Alpha"
				meta[basetypes.MetaLexicalName], meta[basetypes.MetaReceiverType] = "client", "Alpha"
				if mode == "untyped receiver" {
					fact.TypeName = ""
				}
				if mode == "dependent receiver" {
					typed := fact
					typed.Name, typed.Namespace, typed.Kind, typed.TypeName = "Alpha", basetypes.LexicalNamespaceType, basetypes.LexicalType, ""
					additional = append(additional, typed)
				}
			case "namespace alias", "later qualified declaration", "other qualified scope", "value qualifier":
				callee.QualName = "A::choose"
				additional = append(additional, fact)
				qualified := fact
				qualified.Name = "A::choose"
				if mode == "later qualified declaration" {
					qualified.VisibleFrom = basetypes.LexicalPosition{Line: 5, Column: 1}
				}
				additional = append(additional, qualified)
				fact.Name, fact.Kind, fact.TypeName = "Pick", basetypes.LexicalType, "A"
				if mode == "value qualifier" {
					fact.Kind = basetypes.LexicalVariable
				}
				meta[basetypes.MetaLexicalName], meta[basetypes.MetaLookupQualifiedName] = "Pick", "Pick::choose"
			case "closure", "other closure":
				callee.Kind = basetypes.KindClosure
				fact.Kind, fact.Stable, fact.CallableDeclaration = basetypes.LexicalVariable, true, &at
				if mode == "other closure" {
					fact.CallableDeclaration = &basetypes.LexicalPosition{Line: 2, Column: 6}
				}
			case "constructor":
				callee.Kind, fact.Kind = basetypes.KindType, basetypes.LexicalType
			}
			callee.ID = ""
			callee.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, callee}, nil))
			if mode != "missing" {
				addLexicalFile(t, store, caller, append(additional, fact))
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			if mode == "other qualified scope" {
				callee.ScopeID = "other"
			}
			edge := &basetypes.Edge{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: meta}
			blocked := mode == "variable" || mode == "uninitialized" || mode == "missing" || mode == "untyped receiver" || mode == "dependent receiver" || mode == "value qualifier" || mode == "other closure"
			require.Equal(t, blocked, cppLexicalBlocked(ctx, edge, "choose"))
			require.Equal(t, blocked, lexicalBuiltinShadow(ctx, edge, "choose"))
			matched, applicable := cppLexicalCandidate(ctx, edge, callee)
			require.True(t, applicable)
			require.Equal(t, mode != "other token" && mode != "later declaration" && mode != "later qualified declaration" && mode != "other qualified scope", matched)
		})
	}
}

// TestCppAdapterMissingEvidence never treats malformed context as confirmed source lookup.
func TestCppAdapterMissingEvidence(t *testing.T) {
	require.False(t, cppLexicalBlocked(nil, &basetypes.Edge{}, "run"))
	require.True(t, cppDependentReceiver(nil, nil, basetypes.LexicalBindingFact{}))
	require.True(t, cppDependentReceiver(&ResolverContext{lexical: &lexicalContext{}}, &basetypes.Edge{}, basetypes.LexicalBindingFact{TypeName: "T"}))
	require.False(t, cppSourceDeclarationProven(nil, nil, nil))
	edge := &basetypes.Edge{SourceFile: "caller.cpp"}
	node := &basetypes.Node{FilePath: "caller.cpp"}
	require.False(t, cppQualifiedDeclarationProven(nil, edge, node, "A::run"))
	require.False(t, cppQualifiedDeclarationProven(&ResolverContext{lexical: &lexicalContext{}}, edge, node, "A::run"))
	matched, applicable := cppLexicalCandidate(nil, &basetypes.Edge{}, nil)
	require.False(t, matched)
	require.False(t, applicable)
	require.Equal(t, "", cppQualifiedCallName(&basetypes.Edge{}, basetypes.LexicalBindingFact{}))
	require.Equal(t, "A::run", cppNodeQualifiedName(&basetypes.Node{TypeName: "A", Name: "run"}))
	require.Equal(t, "run", cppNodeQualifiedName(&basetypes.Node{Name: "run"}))
}

// TestCppMissingSnapshotInvalidatesSource requires lexical proof even for a previously confirmed AST edge.
func TestCppMissingSnapshotInvalidatesSource(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
	callee := builtinBoundaryNode(t, "choose", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, callee}, nil))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Origin: basetypes.OriginASTResolved}
	require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, "choose"))
	require.True(t, basetypes.IsUnresolvedTarget(edge.To))
	require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
}

// TestCppRefreshPreservesLookupRoot keeps namespace aliases stable when stale blockers are cleared.
func TestCppRefreshPreservesLookupRoot(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "invoke", "caller.cpp", basetypes.LanguageCpp, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "Pick", Kind: basetypes.LexicalImport, TypeName: "A", Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "choose", Language: basetypes.LanguageCpp, NodeKind: basetypes.KindFunction}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "Pick", basetypes.MetaLookupQualifiedName: "Pick::choose", basetypes.MetaLexicalState: basetypes.LexicalUnknown, basetypes.MetaBuiltinShadowed: true}}
	// Parser uncertainty survives fresh ordinary lookup evidence.
	require.False(t, refreshLexicalDecision(ctx, edge))
	require.True(t, cppLexicalBlocked(ctx, edge, "choose"))
	require.True(t, lexicalBuiltinShadow(ctx, edge, "choose"))
	edge.Meta[basetypes.MetaLexicalState] = basetypes.LexicalBound
	for range 2 {
		require.True(t, refreshLexicalDecision(ctx, edge))
		require.Equal(t, "Pick", edge.Meta[basetypes.MetaLexicalName])
		require.Equal(t, "A::choose", cppQualifiedCallName(edge, lexicalLookup(ctx, edge, "choose").Binding))
		require.NotContains(t, edge.Meta, basetypes.MetaLexicalState)
		require.NotContains(t, edge.Meta, basetypes.MetaBuiltinShadowed)
	}
}
