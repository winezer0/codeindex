package graph_sqlite

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestSearchIndexConsistencyRepairsExactMembership retains all corruption checks across reopen.
func TestSearchIndexConsistencyRepairsExactMembership(t *testing.T) {
	for _, tc := range []struct {
		name string
		sql  string
		want searchIndexCounts
	}{
		{"healthy", "", searchIndexCounts{2, 2, 2, 0, 0, 0}},
		{"missing", `DELETE FROM node_search_fts WHERE node_id = 'a'`, searchIndexCounts{2, 1, 1, 1, 0, 0}},
		{"orphan", `INSERT INTO node_search_fts(node_id) VALUES ('orphan')`, searchIndexCounts{2, 3, 3, 0, 1, 0}},
		{"duplicate", `INSERT INTO node_search_fts(node_id) VALUES ('a')`, searchIndexCounts{2, 3, 2, 0, 0, 1}},
		{"equal_counts_wrong_membership", `UPDATE node_search_fts SET node_id = 'orphan' WHERE node_id = 'a'`, searchIndexCounts{2, 2, 2, 1, 1, 0}},
		{"null_does_not_hide_missing", `UPDATE node_search_fts SET node_id = NULL WHERE node_id = 'a'`, searchIndexCounts{2, 2, 1, 1, 1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "search.sqlite")
			store, err := Open(path)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			for _, id := range []string{"a", "b"} {
				require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, FilePath: "main.go"}))
			}
			if tc.sql != "" {
				_, err = store.db.Exec(tc.sql)
				require.NoError(t, err)
			}
			counts, err := readSearchIndexCounts(store.db)
			require.NoError(t, err)
			require.Equal(t, tc.want, counts)
			if tc.sql == "" {
				require.NoError(t, verifySearchIndex(store.db))
			} else {
				require.ErrorContains(t, verifySearchIndex(store.db), "search index consistency failed:")
			}
			require.NoError(t, store.Close())
			store, err = Open(path)
			require.NoError(t, err)
			require.NoError(t, verifySearchIndex(store.db))
			counts, err = readSearchIndexCounts(store.db)
			require.NoError(t, err)
			require.Equal(t, searchIndexCounts{2, 2, 2, 0, 0, 0}, counts)
		})
	}
}

// TestSearchIndexConsistencyReadErrors preserves backend failures instead of declaring a healthy projection.
func TestSearchIndexConsistencyReadErrors(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	_, err = store.db.Exec(`DROP TABLE node_search_fts`)
	require.NoError(t, err)
	require.ErrorContains(t, repairSearchIndexIfNeeded(store.db), "check search index consistency:")
	require.ErrorContains(t, verifySearchIndex(store.db), "verify search index consistency:")
	require.NoError(t, store.Close())
}
