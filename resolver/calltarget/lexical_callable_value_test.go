package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestLexicalCallableValueKeepsBindingName checks literal selection and subsequent visibility validation.
func TestLexicalCallableValueKeepsBindingName(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "invoke", "caller.py", basetypes.LanguagePython, basetypes.KindFunction)
	closure := builtinBoundaryNode(t, "literal", "caller.py", basetypes.LanguagePython, basetypes.KindClosure)
	closure.StartLine, closure.StartCol = 2, 10
	closure.ID = ""
	closure.InitNodeID()
	at := basetypes.LexicalPosition{Line: closure.StartLine, Column: closure.StartCol}
	ready := basetypes.LexicalPosition{Line: 2, Column: 1}
	fact := basetypes.LexicalBindingFact{Name: "action", ScopeID: 1, Kind: basetypes.LexicalVariable,
		Declaration: ready, VisibleFrom: ready, InitializedAt: &ready,
		Events: []basetypes.LexicalBindingEvent{{At: ready, State: basetypes.LexicalBound, CallableDeclaration: at}}}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, closure}, nil))
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{fact})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID,
		Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 4, SourceCol: 1}
	edge.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "action", Language: basetypes.LanguagePython})
	require.True(t, resolveLexicalCallableValue(ctx, edge, "action"))
	require.Equal(t, closure.ID, edge.To)
	require.True(t, resolveLexicalCallableValue(ctx, edge, "action"), "an unchanged authoritative binding remains admitted")
	require.Equal(t, closure.ID, edge.To)
	require.False(t, edge.HasUnresolvedTarget())
	require.Equal(t, "action", edge.Meta[basetypes.MetaLexicalName])
	require.True(t, lexicalCandidateVisible(ctx, edge, closure))
	require.False(t, lexicalBuiltinShadow(ctx, edge, "literal"))
	ctx.callsBySite = buildCallsiteIndex([]*basetypes.Edge{edge})
	result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: "pending", SourceFile: edge.SourceFile, Line: edge.Line, SourceCol: edge.SourceCol,
		Meta: map[string]any{basetypes.MetaCallerCallable: caller.ID, basetypes.MetaReturnsToCall: true}}
	from, err := (&Resolver{}).resolveUnresolvedFromCandidate(ctx, result, "action")
	require.NoError(t, err)
	require.Equal(t, closure.ID, from)
	key := lexicalCallableKey{caller.ScopeID, canonicalGraphPath(caller.FilePath), caller.Language, at.Identity()}
	ctx.lexical.callables[key] = append(ctx.lexical.callables[key], closure)
	require.False(t, resolveLexicalCallableValue(ctx, edge, "action"))
	require.False(t, resolveLexicalCallableValue(nil, edge, "action"))
	require.False(t, resolveLexicalCallableValue(ctx, nil, "action"))
	require.False(t, resolveLexicalCallableValue(ctx, edge, "missing"))
}

// TestLexicalReceiverInvocationBoundaries requires an exact qualified functional protocol.
func TestLexicalReceiverInvocationBoundaries(t *testing.T) {
	for _, test := range []struct {
		name, language, receiver, method string
		want                             bool
	}{
		{"generic function", basetypes.LanguageJava, "java.util.function.Function<String, String>", "apply", true},
		{"supplier", basetypes.LanguageJava, "java.util.function.Supplier<String>", "get", true},
		{"runnable", basetypes.LanguageJava, "java.lang.Runnable", "run", true},
		{"object member", basetypes.LanguageJava, "java.util.function.Function<String, String>", "toString", false},
		{"custom type", basetypes.LanguageJava, "demo.Function<String, String>", "apply", false},
		{"unqualified", basetypes.LanguageJava, "Function<String, String>", "apply", false},
		{"other language", basetypes.LanguageCSharp, "java.util.function.Function<String, String>", "apply", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: test.method, Language: test.language}).InitToNodeID()}
			require.Equal(t, test.want, lexicalReceiverInvocation(edge, test.receiver))
		})
	}
}

// TestLexicalValueInvocationRetainsContextualMemberIdentity distinguishes object members from SAM calls.
func TestLexicalValueInvocationRetainsContextualMemberIdentity(t *testing.T) {
	for _, test := range []struct {
		name, receiver, method string
		want                   bool
	}{
		{"contextual member", "", "length", false},
		{"functional protocol", "java.util.function.Function<String, String>", "apply", true},
		{"functional object member", "java.util.function.Function<String, String>", "toString", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{To: (basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: test.method, Language: basetypes.LanguageJava}).InitToNodeID(), Meta: map[string]any{basetypes.MetaJavaTypeExpression: `{"name":"value"}`}}
			require.Equal(t, test.want, lexicalValueInvocation(edge, test.receiver))
		})
	}
}
