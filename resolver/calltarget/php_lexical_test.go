package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestPHPVariableCallBoundaries rejects uncertain variables without conflating function names.
func TestPHPVariableCallBoundaries(t *testing.T) {
	for _, mode := range []string{"unknown", "typed receiver", "untyped receiver", "closure", "other closure", "ordinary variable", "explicit receiver"} {
		t.Run(mode, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.php", basetypes.LanguagePHP, basetypes.KindFunction)
			closure := builtinBoundaryNode(t, "action", "caller.php", basetypes.LanguagePHP, basetypes.KindClosure)
			closure.StartLine, closure.StartCol = 2, 12
			identity := basetypes.ToNodeFromID(closure.ID)
			identity.ID, identity.StartLine, identity.StartCol = "", 2, 12
			closure.ID = identity.ToNodeID()
			at := basetypes.LexicalPosition{Line: closure.StartLine, Column: closure.StartCol}
			fact := basetypes.LexicalBindingFact{Name: "action", Namespace: basetypes.LexicalNamespaceValue, Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true}
			switch mode {
			case "unknown":
				fact.InitializedAt = nil
			case "typed receiver":
				fact.TypeName = "demo\\client"
			case "closure", "other closure":
				fact.CallableDeclaration = &at
			}
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, closure}, nil))
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := &basetypes.Edge{From: caller.ID, To: closure.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaLexicalName: "action", basetypes.MetaLexicalNamespace: basetypes.LexicalNamespaceValue}}
			if mode == "typed receiver" || mode == "untyped receiver" || mode == "explicit receiver" {
				edge.Meta[basetypes.MetaReceiverType] = "demo\\client"
			}
			if mode == "explicit receiver" {
				delete(edge.Meta, basetypes.MetaLexicalName)
			}
			if mode == "other closure" {
				closure.StartCol++
			}
			blocked := mode == "unknown" || mode == "untyped receiver" || mode == "other closure" || mode == "ordinary variable"
			require.Equal(t, blocked, phpLexicalBlocked(ctx, edge, "action"))
			matched, applicable := phpLexicalCandidate(ctx, edge, closure)
			if mode == "typed receiver" || mode == "explicit receiver" {
				require.False(t, applicable)
			} else {
				require.True(t, applicable)
				require.True(t, matched)
			}
		})
	}
}

// TestPHPNameAdapterBoundaries handles metadata-only names and incomplete contexts safely.
func TestPHPNameAdapterBoundaries(t *testing.T) {
	require.Equal(t, "demo\\run", phpFunctionName(&basetypes.Node{Name: "RUN", Meta: map[string]any{basetypes.MetaNamespace: "Demo"}}))
	require.Nil(t, phpSourceFunctions(nil, &basetypes.Edge{}, "run"))
	ctx := &ResolverContext{lexical: &lexicalContext{}}
	require.Nil(t, phpSourceFunctions(ctx, &basetypes.Edge{}, "run"))
	require.False(t, phpFunctionFact(ctx, &basetypes.Node{}))
	matched, applicable := phpLexicalCandidate(nil, &basetypes.Edge{}, &basetypes.Node{})
	require.False(t, matched)
	require.False(t, applicable)
	require.False(t, phpLexicalBlocked(nil, &basetypes.Edge{}, "run"))
}

// TestPHPImportedArgumentUsesStructuralCallee preserves alias calls after their target spelling changes.
func TestPHPImportedArgumentUsesStructuralCallee(t *testing.T) {
	caller := builtinBoundaryNode(t, "invoke", "caller.php", basetypes.LanguagePHP, basetypes.KindFunction)
	callee := builtinBoundaryNode(t, "choose", "source.php", basetypes.LanguagePHP, basetypes.KindFunction)
	call := &basetypes.Edge{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 12, Origin: basetypes.OriginASTResolved}
	ctx := &ResolverContext{callsBySite: buildCallsiteIndex([]*basetypes.Edge{call})}
	arg := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "pick", Language: basetypes.LanguagePHP, NodeKind: basetypes.KindFunction}).ToNodeID(), Kind: basetypes.EdgeArgOf, SourceFile: caller.FilePath, Line: 4, SourceCol: 12, Meta: map[string]any{basetypes.MetaCallerCallable: caller.ID}}
	require.True(t, (&Resolver{}).resolveArgOfByCallsite(ctx, arg, "pick"))
	require.Equal(t, callee.ID, arg.To)
	require.Equal(t, call.Origin, arg.Origin)
	parameter := builtinBoundaryNode(t, "input", "source.php", basetypes.LanguagePHP, basetypes.KindParam)
	arg.To = parameter.ID
	ctx.outEdgesByNode = map[string][]*basetypes.Edge{parameter.ID: {{From: parameter.ID, To: callee.ID, Kind: basetypes.EdgeParamOf}}}
	require.False(t, (&Resolver{}).resolveArgOfByCallsite(ctx, arg, "input"))
	require.Equal(t, parameter.ID, arg.To, "a correctly owned parameter remains the more precise endpoint")
}

// TestPHPMissingSnapshotInvalidatesBuiltin requires proof of absence before catalog fallback.
func TestPHPMissingSnapshotInvalidatesBuiltin(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "invoke", "caller.php", basetypes.LanguagePHP, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "strlen", NodeKind: basetypes.KindFunction, Language: basetypes.LanguagePHP, ScopeID: caller.ScopeID, IsResolved: true, SystemLayer: basetypes.SystemLayerBuiltin}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Origin: basetypes.OriginASTResolved, ResolutionEvidence: basetypes.EvidenceSystemCatalog, Meta: map[string]any{basetypes.MetaLexicalNamespace: basetypes.LexicalNamespaceFunction}}
	require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, "strlen"))
	require.True(t, basetypes.IsUnresolvedTarget(edge.To))
	require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
	require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
}
