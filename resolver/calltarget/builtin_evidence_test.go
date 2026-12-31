package calltarget

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestBuiltinRejectsArityMismatchedGoShadow preserves lexical binding despite invalid arguments.
func TestBuiltinRejectsArityMismatchedGoShadow(t *testing.T) {
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "app")
	caller.Language, caller.UnitID = basetypes.LanguageGo, "app"
	var err error
	caller.ScopeID, err = scope.BuildScopeID("test", "app", ".")
	require.NoError(t, err)
	caller.WorkspaceID, caller.RepoPrefix, caller.ProjectID = "test", "app", "."
	caller.InitNodeID()
	two, one := basetypes.ExactArity(2), basetypes.ExactArity(1)
	local := makeNode("local", basetypes.KindFunction, "len", "local.go", "app")
	local.Language, local.UnitID, local.ArgCount = basetypes.LanguageGo, "app", &two
	local.ScopeID = caller.ScopeID
	local.WorkspaceID, local.RepoPrefix, local.ProjectID = "test", "app", "."
	local.InitNodeID()
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, ArgCount: &one,
		SourceFile: caller.FilePath, Line: 3, SourceCol: 1,
		To:     basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "len", Language: basetypes.LanguageGo, ArgCount: &one}.InitToNodeID(),
		Origin: basetypes.OriginASTInferred, ResolutionState: basetypes.ResolutionUnresolved}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, local}, []*basetypes.Edge{edge}))
	addLexicalFile(t, store, caller, nil)
	mustResolveAll(t, New(store))
	got := findCallEdge(store, caller.ID)
	require.NotNil(t, got)
	require.True(t, basetypes.IsUnresolvedTarget(got.To), "%#v", got)
	require.Equal(t, basetypes.SystemLayerNone, basetypes.ToNodeFromID(got.To).SystemLayer)
	require.Equal(t, basetypes.ResolutionUnresolved, got.ResolutionState)
	require.Equal(t, true, got.Meta[basetypes.MetaBuiltinShadowed])
	exclusions, err := basetypes.DecodeCandidateExclusions(got.Meta[basetypes.MetaCandidateExclusions])
	require.NoError(t, err)
	require.Equal(t, []basetypes.CandidateExclusion{{CandidateID: local.ID, Evidence: basetypes.EvidenceTypeInference, Reason: basetypes.CandidateExclusionArityConflict, Detail: basetypes.CandidateExclusionArityConflict}}, exclusions)
}

func TestResolveBuiltinSymbolRequiresIntrinsicBuiltinEvidence(t *testing.T) {
	tests := []struct {
		name       string
		language   string
		symbol     string
		nodeKind   basetypes.NodeKind
		wantResult bool
	}{
		{name: "go standard library name", language: basetypes.LanguageGo, symbol: "Get", nodeKind: basetypes.KindFunction, wantResult: false},
		{name: "python standard library name", language: basetypes.LanguagePython, symbol: "system", nodeKind: basetypes.KindFunction, wantResult: false},
		{name: "typescript standard library name", language: basetypes.LanguageTypeScript, symbol: "exec", nodeKind: basetypes.KindFunction, wantResult: false},
		{name: "go intrinsic builtin", language: basetypes.LanguageGo, symbol: "len", nodeKind: basetypes.KindFunction, wantResult: true},
		{name: "python intrinsic builtin", language: basetypes.LanguagePython, symbol: "len", nodeKind: basetypes.KindFunction, wantResult: true},
		{name: "typescript intrinsic builtin", language: basetypes.LanguageTypeScript, symbol: "eval", nodeKind: basetypes.KindFunction, wantResult: true},
		{name: "member call is not a global builtin", language: basetypes.LanguagePython, symbol: "len", nodeKind: basetypes.KindMethod, wantResult: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore()
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "src/main", Language: tt.language}
			edge := &basetypes.Edge{
				From: caller.ID,
				To:   basetypes.ToNode{NodeKind: tt.nodeKind, Name: tt.symbol, Method: tt.symbol, Language: tt.language, IsResolved: false}.InitToNodeID(),
				Kind: basetypes.EdgeCalls,
			}
			if err := store.AddNodeContext(context.Background(), caller); err != nil {
				t.Fatal(err)
			}
			resolver := New(store)
			resolverContext := mustBuildResolverContext(t, context.Background(), store)
			target := basetypes.ToNodeFromID(edge.To)
			resolved, err := resolver.resolveBuiltinSymbol(resolverContext, edge, target, tt.symbol)
			if err != nil {
				t.Fatal(err)
			}
			if resolved != tt.wantResult {
				t.Fatalf("resolveBuiltinSymbol() = %t, want %t", resolved, tt.wantResult)
			}
		})
	}
}
