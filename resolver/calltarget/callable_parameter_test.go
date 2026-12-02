package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCallableParameterCandidates retains explicit inputs without confirming execution contexts.
func TestCallableParameterCandidates(t *testing.T) {
	for _, test := range []struct {
		name                               string
		write, missing, duplicate, foreign bool
		memberKey                          string
		member                             bool
		unqualifiedMethod                  bool
		want                               int
	}{
		{name: "actual closure", want: 1},
		{name: "parameter write", write: true},
		{name: "unknown argument", missing: true},
		{name: "duplicate owner slots", duplicate: true},
		{name: "foreign analysis scope", foreign: true},
		{name: "receiver path is not a callback parameter", memberKey: basetypes.MetaReceiverPath, member: true},
		{name: "Rust receiver is not a callback parameter", memberKey: basetypes.MetaRustRecv, member: true},
		{name: "typed receiver is not a callback parameter", memberKey: basetypes.MetaReceiverType, member: true},
		{name: "receiver variable is not a callback parameter", memberKey: basetypes.MetaReceiver, member: true},
		{name: "unqualified delegate method representation", unqualifiedMethod: true, want: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "invoke", "caller.py", basetypes.LanguagePython, basetypes.KindFunction)
			parameter := builtinBoundaryNode(t, "action", "caller.py", basetypes.LanguagePython, basetypes.KindParam)
			closure := builtinBoundaryNode(t, "literal", "outer.py", basetypes.LanguagePython, basetypes.KindClosure)
			ready := basetypes.LexicalPosition{Line: 1, Column: 1}
			binding := basetypes.LexicalBindingFact{Name: "action", Kind: basetypes.LexicalParameter, Declaration: ready, VisibleFrom: ready, InitializedAt: &ready}
			if test.write {
				binding.Events = []basetypes.LexicalBindingEvent{{At: basetypes.LexicalPosition{Line: 2, Column: 1}, State: basetypes.LexicalBound}}
			}
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, parameter, closure}, nil))
			addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{binding})
			ctx := mustBuildResolverContext(t, t.Context(), store)
			ctx.inEdgesByNode[caller.ID] = []*basetypes.Edge{{Kind: basetypes.EdgeParamOf, From: parameter.ID, To: caller.ID}}
			ctx.inEdgesByNode[parameter.ID] = []*basetypes.Edge{{Kind: basetypes.EdgeArgOf, From: closure.ID, To: parameter.ID}}
			if test.missing {
				ctx.inEdgesByNode[parameter.ID][0].From = "missing"
			}
			if test.duplicate {
				other := *parameter
				other.ID = "other"
				ctx.nodeByID[other.ID] = &other
				ctx.inEdgesByNode[caller.ID] = append(ctx.inEdgesByNode[caller.ID], &basetypes.Edge{Kind: basetypes.EdgeParamOf, From: other.ID, To: caller.ID})
			}
			if test.foreign {
				ctx.nodeByID[closure.ID].ScopeID = "foreign"
			}
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "action", Language: basetypes.LanguagePython}).ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1}
			if test.member {
				edge.Meta = map[string]any{test.memberKey: "action"}
				require.False(t, resolveLexicalCallableParameter(ctx, edge, "action"))
				require.Nil(t, edge.Meta[basetypes.MetaCallableParameterCandidate])
				return
			}
			if test.unqualifiedMethod {
				edge.To = (basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "action", Language: basetypes.LanguagePython}).ToNodeID()
			}
			require.True(t, resolveLexicalCallableParameter(ctx, edge, "action"))
			require.True(t, basetypes.IsUnresolvedTarget(edge.To))
			require.Equal(t, basetypes.RefContextCallback, edge.Meta[basetypes.MetaRefContext])
			candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
			require.NoError(t, err)
			require.Len(t, candidates, test.want)
			if test.want > 0 {
				require.Equal(t, closure.ID, candidates[0].CandidateID)
			}
		})
	}
}

// TestCallableArgumentInitializer uses the argument's value binding rather than callee metadata.
func TestCallableArgumentInitializer(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "outer", "outer.py", basetypes.LanguagePython, basetypes.KindFunction)
	variable := builtinBoundaryNode(t, "selected", "outer.py", basetypes.LanguagePython, basetypes.KindLocal)
	closure := builtinBoundaryNode(t, "literal", "outer.py", basetypes.LanguagePython, basetypes.KindClosure)
	closure.StartLine, closure.StartCol = 2, 12
	closure.ID = ""
	closure.InitNodeID()
	at := basetypes.LexicalPosition{Line: 2, Column: 12}
	ready := basetypes.LexicalPosition{Line: 2, Column: 1}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, variable, closure}, nil))
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: variable.Name, Kind: basetypes.LexicalVariable, Declaration: ready, VisibleFrom: ready, InitializedAt: &ready, CallableAt: &ready, CallableDeclaration: &at}})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	argument := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: variable.ID, SourceFile: caller.FilePath, Line: 4, SourceCol: 1, Meta: map[string]any{basetypes.MetaCallerCallable: caller.ID, basetypes.MetaLexicalName: "callee"}}
	direct := &basetypes.Edge{Kind: basetypes.EdgeArgOf, From: caller.ID, SourceFile: caller.FilePath, Line: 4, SourceCol: 3}
	targets, err := CallableArgumentTargets(t.Context(), store, []*basetypes.Edge{argument, direct})
	require.NoError(t, err)
	require.Equal(t, map[basetypes.EdgeKey]string{
		basetypes.EdgeKeyOf(argument): closure.ID, basetypes.EdgeKeyOf(direct): caller.ID,
	}, targets)
	require.Equal(t, "callee", argument.Meta[basetypes.MetaLexicalName])
	delete(argument.Meta, basetypes.MetaCallerCallable)
	targets, err = CallableArgumentTargets(t.Context(), store, []*basetypes.Edge{argument})
	require.NoError(t, err)
	require.Empty(t, targets)
	require.False(t, resolveLexicalCallableParameter(nil, argument, "selected"))
	require.False(t, resolveLexicalCallableParameter(ctx, nil, "selected"))
	require.False(t, resolveLexicalCallableParameter(ctx, argument, "selected"))
}

// TestCopyCallableParameterContext detaches resolver ownership from parser-owned callback metadata.
func TestCopyCallableParameterContext(t *testing.T) {
	call := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCallableParameterCandidate: true, basetypes.MetaFnValueName: "action", basetypes.MetaRefContext: basetypes.RefContextCallback}}
	target := &basetypes.Edge{}
	require.True(t, copyCallableParameterContext(target, call))
	require.Equal(t, call.Meta, target.Meta)
	require.False(t, copyCallableParameterContext(target, call))
	require.True(t, copyCallableParameterContext(target, &basetypes.Edge{}))
	require.Empty(t, target.Meta)
	parserOwned := &basetypes.Edge{Meta: map[string]any{basetypes.MetaRefContext: basetypes.RefContextCallback}}
	require.False(t, copyCallableParameterContext(parserOwned, &basetypes.Edge{}))
	require.Equal(t, basetypes.RefContextCallback, parserOwned.Meta[basetypes.MetaRefContext])
	require.False(t, copyCallableParameterContext(nil, call))
	require.False(t, copyCallableParameterContext(target, nil))
}
