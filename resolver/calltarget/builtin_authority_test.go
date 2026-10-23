package calltarget

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestBuiltinPreservesStrongAuthority prevents lexical and catalog evidence from replacing LSP decisions.
func TestBuiltinPreservesStrongAuthority(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, origin := range []string{basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch} {
			for _, builtin := range []bool{false, true} {
				t.Run(backend+"/"+origin+"/"+map[bool]string{false: "source", true: "builtin"}[builtin], func(t *testing.T) {
					assertBuiltinAuthority(t, builtinAuthorityStore(t, backend), origin, builtin)
				})
			}
		}
	}
}

// builtinAuthorityStore provides either backend with isolated test persistence.
func builtinAuthorityStore(t *testing.T, backend string) graph_store.ContextGraphWriter {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New()
	}
	db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

// assertBuiltinAuthority verifies repeated resolver passes retain the complete authoritative decision.
func assertBuiltinAuthority(t *testing.T, store graph_store.ContextGraphWriter, origin string, builtin bool) {
	t.Helper()
	caller := builtinBoundaryNode(t, "Caller", "caller.go", basetypes.LanguageGo, basetypes.KindFunction)
	source := builtinBoundaryNode(t, "len", "local.go", basetypes.LanguageGo, basetypes.KindFunction)
	param := builtinBoundaryNode(t, "len", caller.FilePath, basetypes.LanguageGo, basetypes.KindParam)
	one := basetypes.ExactArity(1)
	source.ArgCount = &one
	source.InitNodeID()
	target := source.ID
	nodes := []*basetypes.Node{caller, source, param}
	evidence := basetypes.EvidenceLSP
	if builtin {
		target = (basetypes.ToNode{Name: "len", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: caller.ScopeID, IsResolved: true, SystemLayer: basetypes.SystemLayerBuiltin, ArgCount: &one}).ToNodeID()
		evidence |= basetypes.EvidenceSystemCatalog
		system := &basetypes.Node{Name: "len", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: caller.ScopeID, WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix, ProjectID: caller.ProjectID, SystemLayer: basetypes.SystemLayerBuiltin, ArgCount: &one}
		system.InitNodeID()
		require.Equal(t, target, system.ID)
		nodes = append(nodes, system)
	}
	call := &basetypes.Edge{From: caller.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 2, ArgCount: &one, Origin: origin, ResolutionState: basetypes.ResolutionResolved, ResolutionEvidence: evidence}
	require.NoError(t, store.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{
		{From: param.ID, To: caller.ID, Kind: basetypes.EdgeParamOf}, call,
	}))
	for range 2 {
		mustResolveAll(t, New(store))
		var calls []*basetypes.Edge
		for _, edge := range testutil.AllEdges(t, t.Context(), store) {
			if edge.From == caller.ID && edge.Kind == basetypes.EdgeCalls {
				calls = append(calls, edge)
			}
		}
		require.Len(t, calls, 1)
		require.Equal(t, target, calls[0].To)
		require.Equal(t, origin, calls[0].Origin)
		require.Equal(t, basetypes.ResolutionResolved, calls[0].ResolutionState)
		require.Equal(t, evidence, calls[0].ResolutionEvidence)
		require.Empty(t, resolution.ExistingCandidateIDs(calls[0]))
		require.NotContains(t, calls[0].Meta, basetypes.MetaBuiltinShadowed)
	}
}
