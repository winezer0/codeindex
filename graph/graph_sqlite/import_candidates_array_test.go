package graph_sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestImportCandidatesArrayContract verifies normalized writes, strict reads and caller isolation.
func TestImportCandidatesArrayContract(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	binding := graph_store.ImportBinding{Language: basetypes.LanguageGo, FilePath: "a.go", ImportPath: "example/pkg", LocalName: "pkg", ImportedName: "pkg", ImportSiteID: "site", BindingKind: basetypes.ImportBindingKindNamed, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(t.Context(), codeScope, "a.go", []graph_store.ImportBinding{binding}))
	var raw string
	require.NoError(t, s.db.QueryRow(`SELECT candidate_unit_ids FROM import_bindings`).Scan(&raw))
	require.Equal(t, "[]", raw)
	binding.CandidateUnitIDs = []string{"unit-a", "", "unit-a", "unit-b"}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(t.Context(), codeScope, "a.go", []graph_store.ImportBinding{binding}))
	require.Equal(t, []string{"unit-a", "", "unit-a", "unit-b"}, binding.CandidateUnitIDs)
	got, found, err := s.FindImportBindingInScopeContext(t.Context(), codeScope, "a.go", "pkg")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, []string{"unit-a", "unit-b"}, got.CandidateUnitIDs)
	for _, value := range []string{"null", "{}", "3", "invalid"} {
		_, err = s.db.Exec(`UPDATE import_bindings SET candidate_unit_ids=?`, value)
		require.Error(t, err)
	}
	_, err = s.db.Exec(`PRAGMA ignore_check_constraints=ON`)
	require.NoError(t, err)
	_, err = s.db.Exec(`UPDATE import_bindings SET candidate_unit_ids='null'`)
	require.NoError(t, err)
	_, _, err = s.FindImportBindingInScopeContext(t.Context(), codeScope, "a.go", "pkg")
	require.ErrorContains(t, err, "JSON array")
}
