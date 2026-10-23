package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestVisibleSourceBuiltinBoundary exercises lexical decisions independently of catalog lookup.
func TestVisibleSourceBuiltinBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, language                string
		count, arity                  int
		parameter, prebound, receiver bool
	}{
		{name: "go unique", language: basetypes.LanguageGo, count: 1, arity: 1},
		{name: "go ambiguous", language: basetypes.LanguageGo, count: 2, arity: 1},
		{name: "go arity conflict", language: basetypes.LanguageGo, count: 1, arity: 2},
		{name: "go prebound conflict", language: basetypes.LanguageGo, count: 1, arity: 2, prebound: true},
		{name: "go callable parameter", language: basetypes.LanguageGo, parameter: true},
		{name: "go prebound parameter", language: basetypes.LanguageGo, parameter: true, prebound: true},
		{name: "kotlin unique", language: basetypes.LanguageKotlin, count: 1, arity: 1},
		{name: "kotlin ambiguous", language: basetypes.LanguageKotlin, count: 2, arity: 1, prebound: true},
		{name: "receiver excluded", language: basetypes.LanguageGo, count: 1, receiver: true},
		{name: "no source", language: basetypes.LanguageGo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "caller", tc.language, basetypes.KindFunction)
			nodes := []*basetypes.Node{caller}
			var sources []*basetypes.Node
			for i := 0; i < tc.count; i++ {
				node := builtinBoundaryNode(t, "len", []string{"first", "second"}[i], tc.language, basetypes.KindFunction)
				arity := basetypes.ExactArity(tc.arity)
				node.ArgCount = &arity
				node.InitNodeID()
				sources = append(sources, node)
				nodes = append(nodes, node)
			}
			var edges []*basetypes.Edge
			if tc.parameter {
				parameter := builtinBoundaryNode(t, "len", caller.FilePath, tc.language, basetypes.KindParam)
				nodes = append(nodes, parameter)
				edges = append(edges, &basetypes.Edge{From: parameter.ID, To: caller.ID, Kind: basetypes.EdgeParamOf})
			}
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
			if tc.language == basetypes.LanguageGo {
				var bindings []basetypes.LexicalBindingFact
				if tc.parameter {
					at := basetypes.LexicalPosition{Line: 1, Column: 1}
					bindings = append(bindings, basetypes.LexicalBindingFact{Name: "len", ScopeID: 1, Kind: basetypes.LexicalParameter, Declaration: at, VisibleFrom: at, InitializedAt: &at})
				}
				addLexicalFile(t, store, caller, bindings)
			}
			ctx := mustBuildResolverContext(t, t.Context(), store)
			one := basetypes.ExactArity(1)
			target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "len", Language: tc.language, ScopeID: caller.ScopeID, ArgCount: &one, IsResolved: tc.prebound}
			if tc.prebound {
				target.SystemLayer = basetypes.SystemLayerBuiltin
			}
			edge := &basetypes.Edge{From: caller.ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, ArgCount: &one, Origin: basetypes.OriginASTInferred}
			if tc.prebound {
				edge.ResolutionState, edge.ResolutionEvidence = basetypes.ResolutionResolved, basetypes.EvidenceSystemCatalog
			}
			if tc.receiver {
				edge.Meta = map[string]any{basetypes.MetaReceiver: "unknown"}
			}
			handled := New(store).resolveVisibleSourceCallable(ctx, edge, "len")
			require.Equal(t, !tc.receiver && (tc.count > 0 || tc.parameter), handled)
			if !handled {
				return
			}
			require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
			if tc.count == 1 && tc.arity == 1 {
				require.Equal(t, sources[0].ID, edge.To)
				require.Equal(t, basetypes.OriginASTResolved, edge.Origin)
				return
			}
			require.True(t, basetypes.IsUnresolvedTarget(edge.To))
			require.Equal(t, basetypes.SystemLayerNone, basetypes.ToNodeFromID(edge.To).SystemLayer)
			if tc.count == 2 {
				require.ElementsMatch(t, []string{sources[0].ID, sources[1].ID}, resolution.ExistingCandidateIDs(edge))
			}
		})
	}
}

// builtinBoundaryNode creates a canonical source node within a single explicit test scope.
func builtinBoundaryNode(t *testing.T, name, file, language string, kind basetypes.NodeKind) *basetypes.Node {
	t.Helper()
	scopeID, err := scope.BuildScopeID("test", "app", ".")
	require.NoError(t, err)
	node := &basetypes.Node{Name: name, FilePath: file, Kind: kind, Language: language, UnitID: "app", PkgName: "app", ScopeID: scopeID, WorkspaceID: "test", RepoPrefix: "app", ProjectID: "."}
	node.InitNodeID()
	return node
}
