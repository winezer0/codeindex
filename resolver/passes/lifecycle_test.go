package passes

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
)

// TestPassCancellationDoesNotPublishSuccess exercises cancellation at every public attribution stage.
func TestPassCancellationDoesNotPublishSuccess(t *testing.T) {
	for name, run := range map[string]func(context.Context, graph_store.ContextGraphWriter) (int, error){
		"attribution": RunFileAttributionPasses, "receiver": ResolveMethodCallRebind,
		"scope": BindBareNameScopeRefs, "go builtins": ResolveBuiltins, "language builtins": ResolveLanguageBuiltins,
		"external": SynthesizeExternalCalls, "provenance": NormalizeExternalCallProvenance,
		"implements": InferImplements, "speculative": ResolveSpeculativeDispatch, "guard": GuardCrossPackageCalls,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			count, err := run(ctx, graph_memory.New())
			require.ErrorIs(t, err, context.Canceled)
			require.Zero(t, count)
		})
	}
	count, err := RunFileAttributionPasses(t.Context(), graph_memory.New())
	require.NoError(t, err)
	require.Zero(t, count)
}

// TestLanguageBuiltinPassMaterializesAndIsIdempotent checks the late pass rather than its lookup helpers.
func TestLanguageBuiltinPassMaterializesAndIsIdempotent(t *testing.T) {
	for _, language := range []string{basetypes.LanguagePython, basetypes.LanguageKotlin} {
		t.Run(language, func(t *testing.T) {
			g := graph_memory.New()
			caller := &basetypes.Node{Name: "inspect", Kind: basetypes.KindFunction, FilePath: "service", Language: language}
			caller.InitNodeID()
			require.NoError(t, g.AddNodeContext(t.Context(), caller))
			name := "len"
			argc := 1
			if language == basetypes.LanguageKotlin {
				name = "run"
			}
			arity := basetypes.ExactArity(argc)
			edge := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: name, NodeKind: basetypes.KindFunction}).InitToNodeID(), Kind: basetypes.EdgeCalls, ArgCount: &arity, SourceFile: caller.FilePath, Line: 1}
			require.NoError(t, g.AddEdgeContext(t.Context(), edge))
			count, _, err := ResolveLanguageBuiltinsWithFilter(t.Context(), g, callfilter.NewFilter(nil))
			require.NoError(t, err)
			require.Equal(t, 1, count)
			edges, err := g.GetOutEdgesContext(t.Context(), caller.ID)
			require.NoError(t, err)
			require.Len(t, edges, 1)
			node, err := graph_store.ReadNodeStrict(t.Context(), g, edges[0].To)
			require.NoError(t, err)
			require.NotNil(t, node)
			require.True(t, node.HasNativeIdentity())
			target := node.IdentityTarget()
			require.True(t, target.IsResolved)
			require.Equal(t, name, target.Name)
			require.Equal(t, language, target.Language)
			require.Equal(t, basetypes.SystemLayerBuiltin, target.SystemLayer)
			count, err = ResolveLanguageBuiltins(t.Context(), g)
			require.NoError(t, err)
			require.Zero(t, count)
		})
	}
}

// TestReceiverRebindLegacyBoundary checks supported legacy placeholders and rejects ambiguous owners.
func TestReceiverRebindLegacyBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, target, language string
		duplicate, want        bool
	}{
		{"legacy owner", "pkg/method.go::Worker", basetypes.LanguageGo, false, true},
		{"unknown owner", "pkg/method.go::Other", basetypes.LanguageGo, false, false},
		{"other directory", "elsewhere/method.go::Worker", basetypes.LanguageGo, false, false},
		{"empty owner", "pkg/method.go::", basetypes.LanguageGo, false, false},
		{"invalid placeholder", "invalid", basetypes.LanguageGo, false, false},
		{"non Go method", "pkg/method.go::Worker", basetypes.LanguageJava, false, false},
		{"ambiguous owner", "pkg/method.go::Worker", basetypes.LanguageGo, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := graph_memory.New()
			owner := &basetypes.Node{Name: "Worker", Kind: basetypes.KindType, FilePath: "pkg/type.go", Language: basetypes.LanguageGo}
			owner.InitNodeID()
			require.NoError(t, g.AddNodeContext(t.Context(), owner))
			if tc.duplicate {
				other := *owner
				other.FilePath = "pkg/other.go"
				other.InitNodeID()
				require.NoError(t, g.AddNodeContext(t.Context(), &other))
			}
			method := &basetypes.Node{Name: "Run", Kind: basetypes.KindMethod, FilePath: "pkg/method.go", Language: tc.language}
			method.InitNodeID()
			require.NoError(t, g.AddNodeContext(t.Context(), method))
			// This raw placeholder is the legacy input accepted by this pass, not a new canonical identity.
			require.NoError(t, g.AddEdgeContext(t.Context(), &basetypes.Edge{From: method.ID, To: tc.target, Kind: basetypes.EdgeMemberOf}))
			count, err := ResolveMethodCallRebind(t.Context(), g)
			require.NoError(t, err)
			want := 0
			target := tc.target
			if tc.want {
				want = 1
				target = owner.ID
			}
			require.Equal(t, want, count)
			edges, err := g.GetOutEdgesContext(t.Context(), method.ID)
			require.NoError(t, err)
			require.Len(t, edges, 1)
			require.Equal(t, target, edges[0].To)
			count, err = ResolveMethodCallRebind(t.Context(), g)
			require.NoError(t, err)
			require.Zero(t, count)
		})
	}
}

// TestScopeBindingAmbiguityAndVisibility preserves unknown targets instead of selecting a later declaration.
func TestScopeBindingAmbiguityAndVisibility(t *testing.T) {
	param := scopeNode{id: "parameter", name: "value", kind: basetypes.KindParam}
	local := scopeNode{id: "local", name: "value", kind: basetypes.KindLocal, startLine: 3}
	for _, tc := range []struct {
		name  string
		nodes []scopeNode
		line  int
		want  string
	}{
		{"parameter", []scopeNode{param}, 1, "parameter"},
		{"later local", []scopeNode{param, local}, 2, "parameter"},
		{"visible local", []scopeNode{param, local}, 3, "local"},
		{"other name", []scopeNode{local}, 2, ""},
		{"ambiguous local", []scopeNode{local, {id: "other", name: "value", kind: basetypes.KindLocal, startLine: 3}}, 4, ""},
		{"ambiguous parameter", []scopeNode{param, {id: "other", name: "value", kind: basetypes.KindParam}}, 1, ""},
		{"newest local", []scopeNode{local, {id: "new", name: "value", kind: basetypes.KindLocal, startLine: 4}}, 5, "new"},
	} {
		t.Run(tc.name, func(t *testing.T) { require.Equal(t, tc.want, pickInScopeBinding(tc.nodes, "value", tc.line)) })
	}
}

// TestDynamicBudgetAndExternalScopeAreConservative verifies bounded discovery cannot confirm identity.
func TestDynamicBudgetAndExternalScopeAreConservative(t *testing.T) {
	edge := &basetypes.Edge{To: (basetypes.ToNode{Name: "run", NodeKind: basetypes.KindMethod}).InitToNodeID()}
	before := edge.To
	require.False(t, markDynamicTruncated(nil, "test", 20))
	require.True(t, markDynamicTruncated(edge, "test", 20))
	require.Equal(t, before, edge.To)
	require.Zero(t, dynamicEvidenceStateOf(edge).Count)
	require.Equal(t, 20, edge.Meta[basetypes.MetaCandidateTotal])
	require.Equal(t, true, edge.Meta[basetypes.MetaCandidateTruncated])
	require.Equal(t, basetypes.ResolutionUnresolved, edge.ResolutionState)
	require.False(t, markDynamicTruncated(edge, "test", 20))
	target := "scope-a"
	require.True(t, externalTargetScopeMatches(target, nil))
	require.True(t, externalTargetScopeMatches(target, &basetypes.Node{}))
	require.True(t, externalTargetScopeMatches(target, &basetypes.Node{ScopeID: "scope-a"}))
	require.False(t, externalTargetScopeMatches(target, &basetypes.Node{ScopeID: "scope-b"}))
	require.False(t, isExternalTarget(before, basetypes.ModuleUnknown))
	ctx := t.Context()
	g := graph_memory.New()
	require.Empty(t, nodeScopeID(nil))
	require.Equal(t, "scope-a", nodeScopeID(&basetypes.Node{ScopeID: "scope-a"}))
	caller := &basetypes.Node{Name: "inspect", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython, FilePath: "service.py"}
	caller.InitNodeID()
	require.NoError(t, g.AddNodeContext(ctx, caller))
	lang, err := callerLanguage(ctx, g, caller.ID)
	require.NoError(t, err)
	require.Equal(t, basetypes.LanguagePython, lang)
	lang, err = callerLanguage(ctx, g, "missing")
	require.NoError(t, err)
	require.Empty(t, lang)
}
