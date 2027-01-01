package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// addLexicalFile supplies explicit complete facts to synthetic resolver unit graphs.
func addLexicalFile(t testing.TB, store graph_store.ContextGraphWriter, caller *basetypes.Node, bindings []basetypes.LexicalBindingFact) {
	t.Helper()
	for i := range bindings {
		bindings[i].ScopeID = 2
	}
	snapshot := &basetypes.LexicalSnapshot{Version: basetypes.LexicalVersion, Complete: true, Scopes: []basetypes.LexicalScopeFact{
		{ID: 1, Kind: basetypes.LexicalFile, Start: basetypes.LexicalPosition{Line: 1, Column: 1}, End: basetypes.LexicalPosition{Line: 100, Column: 1}},
		{ID: 2, ParentID: 1, Kind: basetypes.LexicalFunction, Start: basetypes.LexicalPosition{Line: 1, Column: 1}, End: basetypes.LexicalPosition{Line: 99, Column: 1}},
	}, Bindings: bindings}
	wire, err := lexical.Encode(snapshot)
	require.NoError(t, err)
	file := &basetypes.Node{Kind: basetypes.KindFile, Name: caller.FilePath, FilePath: caller.FilePath, Language: caller.Language, PkgName: caller.PkgName, ScopeID: caller.ScopeID, UnitID: caller.UnitID, WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix, ProjectID: caller.ProjectID, Meta: map[string]any{basetypes.MetaLexicalSnapshot: wire}}
	file.InitNodeID()
	require.NoError(t, store.AddNodeContext(t.Context(), file))
}

// TestMissingLexicalFactsNeverBindBuiltin preserves unknown evidence on weak prebound targets.
func TestMissingLexicalFactsNeverBindBuiltin(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	builtin := builtinBoundaryNode(t, "len", "", basetypes.LanguageGo, basetypes.KindFunction)
	builtin.SystemLayer = basetypes.SystemLayerBuiltin
	builtin.PkgName = ""
	builtin.InitNodeID()
	require.NoError(t, store.AddNodeContext(t.Context(), builtin))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := nativeTargetEdge(&basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Origin: basetypes.OriginASTResolved, ResolutionEvidence: basetypes.EvidenceSystemCatalog}, (basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: caller.ScopeID, IsResolved: true, SystemLayer: basetypes.SystemLayerBuiltin}))
	require.Equal(t, builtin.ID, edge.To)
	require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, "len"))
	require.True(t, edge.HasUnresolvedTarget())
	require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
	require.NotContains(t, edge.Meta, basetypes.MetaBuiltinShadowed)
	require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
}

// TestLexicalFilesAreIsolatedByAnalysisScope rejects cross-project file-path collisions.
func TestLexicalFilesAreIsolatedByAnalysisScope(t *testing.T) {
	store := newTestStore()
	first := builtinBoundaryNode(t, "First", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
	second := *first
	second.Name = "Second"
	second.RepoPrefix = "other"
	var err error
	second.ScopeID, err = scope.BuildScopeID(second.WorkspaceID, second.RepoPrefix, second.ProjectID)
	require.NoError(t, err)
	second.InitNodeID()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{first, &second}, nil))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, first, []basetypes.LexicalBindingFact{{Name: "len", Kind: basetypes.LexicalParameter, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	addLexicalFile(t, store, &second, nil)
	ctx := mustBuildResolverContext(t, t.Context(), store)
	call := &basetypes.Edge{From: first.ID, SourceFile: "caller.go", Line: 3, SourceCol: 1}
	require.Equal(t, basetypes.LexicalBound, goLexicalLookup(ctx, call, "len").State)
	call.From = second.ID
	require.Equal(t, basetypes.LexicalAbsent, goLexicalLookup(ctx, call, "len").State)
	for _, node := range ctx.nodeByID {
		if node.Kind == basetypes.KindFile {
			node.Meta[basetypes.MetaLexicalSnapshot] = "{"
			require.NoError(t, store.AddNodeContext(t.Context(), node))
			break
		}
	}
	_, err = buildResolverContext(t.Context(), store)
	require.ErrorContains(t, err, "caller.go")
}

// TestChangedLexicalFactsClearOldShadowDecisions checks re-resolution without reparsing the caller.
func TestChangedLexicalFactsClearOldShadowDecisions(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "len", Kind: basetypes.LexicalVariable, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	one := basetypes.ExactArity(1)
	edge := nativeTargetEdge(&basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, ArgCount: &one, Origin: basetypes.OriginASTInferred}, (basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: caller.ScopeID, ArgCount: &one}))
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller}, []*basetypes.Edge{edge}))
	mustResolveAll(t, New(store))
	got := findCallEdge(store, caller.ID)
	require.True(t, got.HasUnresolvedTarget())
	require.Equal(t, true, got.Meta[basetypes.MetaBuiltinShadowed])
	addLexicalFile(t, store, caller, nil)
	mustResolveAll(t, New(store))
	got = findCallEdge(store, caller.ID)
	require.Equal(t, basetypes.SystemLayerBuiltin, persistedTestTarget(t, store, got).SystemLayer)
	require.NotContains(t, got.Meta, basetypes.MetaBuiltinShadowed)
	require.NotContains(t, got.Meta, basetypes.MetaLexicalState)
}

// TestUnknownLexicalFactsRetainCandidatesAndExclusions preserves the shared candidate gate.
func TestUnknownLexicalFactsRetainCandidatesAndExclusions(t *testing.T) {
	for _, arity := range []int{1, 2} {
		t.Run(string(rune('0'+arity)), func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
			source := builtinBoundaryNode(t, "len", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
			count := basetypes.ExactArity(arity)
			source.ArgCount = &count
			source.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, source}, nil))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			one := basetypes.ExactArity(1)
			edge := nativeTargetEdge(&basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, ArgCount: &one}, (basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: caller.ScopeID, ArgCount: &one}))
			require.True(t, New(store).resolveVisibleSourceCallable(ctx, edge, "len"))
			require.True(t, edge.HasUnresolvedTarget())
			require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
			if arity == 1 {
				require.Equal(t, []string{source.ID}, resolution.ExistingCandidateIDs(edge))
			} else {
				exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
				require.NoError(t, err)
				require.Len(t, exclusions, 1)
				require.Equal(t, source.ID, exclusions[0].CandidateID)
				require.Equal(t, basetypes.CandidateExclusionArityConflict, exclusions[0].Reason)
			}
		})
	}
}

// TestLexicalLookupMissingContext keeps absent ownership evidence unknown.
func TestLexicalLookupMissingContext(t *testing.T) {
	unknown := basetypes.LexicalLookup{State: basetypes.LexicalUnknown}
	require.Equal(t, unknown, lexicalLookup(nil, nil, "len"))
	ctx := &ResolverContext{lexical: &lexicalContext{}, nodeByID: map[string]*basetypes.Node{}}
	require.Equal(t, unknown, lexicalLookup(ctx, &basetypes.Edge{From: "missing"}, "len"))
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "caller.py", basetypes.LanguagePython, basetypes.KindFunction)
	require.NoError(t, store.AddNodeContext(t.Context(), caller))
	at := basetypes.LexicalPosition{Line: 2, Column: 1}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{{Name: "alias", Kind: basetypes.LexicalImport, Declaration: at, VisibleFrom: at, InitializedAt: &at}})
	ctx = mustBuildResolverContext(t, t.Context(), store)
	got := lexicalLookup(ctx, &basetypes.Edge{From: caller.ID, SourceFile: caller.FilePath, Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaImportLocalName: "alias"}}, "len")
	require.Equal(t, basetypes.LexicalBound, got.State)
	require.Equal(t, "alias", got.Binding.Name)
}
