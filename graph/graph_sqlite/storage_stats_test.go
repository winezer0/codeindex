package graph_sqlite

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
)

// TestStorageStats covers in-memory, on-disk, missing-file and cancelled collection.
func TestStorageStats(t *testing.T) {
	for _, memory := range []bool{true, false} {
		t.Run(map[bool]string{true: "memory", false: "disk"}[memory], func(t *testing.T) {
			path := ":memory:"
			if !memory {
				path = filepath.Join(t.TempDir(), "space.sqlite")
			}
			s, err := Open(path)
			require.NoError(t, err)
			defer s.Close()
			stats, err := s.CollectStorageStats(t.Context())
			require.NoError(t, err)
			require.Equal(t, databaseSchemaVersion, stats.SchemaVersion)
			require.Positive(t, stats.PageCount)
			require.NotEmpty(t, stats.Tables)
			if stats.DBStatSupported {
				require.NotEmpty(t, stats.Objects)
				require.GreaterOrEqual(t, stats.UnattributedBytes, int64(0))
			} else {
				require.NotEmpty(t, stats.DBStatUnavailable)
			}
			for _, name := range stats.IndexNames {
				require.NotEqual(t, "code_scopes_by_repository", name)
				require.NotEqual(t, "import_bindings_by_file", name)
			}
			if memory {
				require.Zero(t, stats.DatabaseBytes)
				require.Zero(t, stats.WALBytes)
			} else {
				require.Positive(t, stats.DatabaseBytes)
			}
			again, err := s.CollectStorageStats(t.Context())
			require.NoError(t, err)
			require.Equal(t, stats.Tables, again.Tables)
			require.Equal(t, stats.Objects, again.Objects)
			_, err = json.Marshal(stats)
			require.NoError(t, err)
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			_, err = s.CollectStorageStats(ctx)
			require.ErrorIs(t, err, context.Canceled)
			_, err = s.CollectStorageStats(nil)
			require.Error(t, err)
			s.dbPath = filepath.Join(t.TempDir(), "missing.sqlite")
			_, err = s.CollectStorageStats(t.Context())
			require.Error(t, err)
		})
	}
}

// TestStorageReadBenchmarks bounds sampling and reports initial and percentile timings separately.
func TestStorageReadBenchmarks(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	for _, samples := range []int{1, 3} {
		results, err := s.MeasureStorageReads(t.Context(), samples)
		require.NoError(t, err)
		require.Len(t, results, 7)
		for _, item := range results {
			require.Equal(t, samples, item.Samples)
			require.GreaterOrEqual(t, item.FirstNS, int64(0))
			require.Positive(t, item.P50NS)
			require.GreaterOrEqual(t, item.P95NS, item.P50NS)
		}
	}
	for _, samples := range []int{0, -1, 1001} {
		_, err := s.MeasureStorageReads(t.Context(), samples)
		require.Error(t, err)
	}
	_, err = s.MeasureStorageReads(nil, 1)
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = s.MeasureStorageReads(ctx, 1)
	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, s.Close())
	_, err = s.MeasureStorageReads(t.Context(), 1)
	require.Error(t, err)
}

// TestStorageProvenanceAndFailures verifies populated reports and errors from closed or malformed sources.
func TestStorageProvenanceAndFailures(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	codeScope := testEvictScope("repo")
	require.NoError(t, s.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, IndexedSHA: "revision", Dirty: true, IndexedAt: 42, WorkspaceFP: "fingerprint", AnalysisContractSnapshot: "contract"}))
	stats, err := s.CollectStorageStats(t.Context())
	require.NoError(t, err)
	require.Equal(t, []StorageIndexState{{ScopeID: codeScope.ScopeID, IndexedSHA: "revision", Dirty: true, IndexedAt: 42, WorkspaceFingerprint: "fingerprint", AnalysisContractSnapshot: "contract"}}, stats.IndexedScopes)
	require.Equal(t, len(stats.IndexNames), stats.IndexCount)
	tx, err := s.db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	count, err := consumeStorageRead(t.Context(), tx, `SELECT 1 UNION ALL SELECT 2`)
	require.NoError(t, err)
	require.Equal(t, 2, count)
	_, err = consumeStorageRead(t.Context(), tx, `SELECT * FROM missing_table`)
	require.Error(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Millisecond)
	defer cancel()
	_, err = consumeStorageRead(ctx, tx, `WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<10000000) SELECT x FROM n`)
	require.Error(t, err)
	require.NoError(t, tx.Rollback())
	require.Error(t, collectStorageTables(t.Context(), tx, &StorageStats{}))
	require.Error(t, collectStorageObjects(t.Context(), tx, &StorageStats{}))
	require.Error(t, collectStorageProvenance(t.Context(), tx, &StorageStats{}))
	require.NoError(t, s.Close())
	_, err = s.CollectStorageStats(t.Context())
	require.Error(t, err)
	for _, table := range []string{"codeindex_meta", "code_scopes"} {
		store, err := Open(":memory:")
		require.NoError(t, err)
		_, err = store.db.Exec(`DROP TABLE ` + table)
		require.NoError(t, err)
		_, err = store.CollectStorageStats(t.Context())
		require.Error(t, err)
		require.NoError(t, store.Close())
	}
}

// TestRedundantIndexRemovalKeepsLookupPlans verifies replacement access paths still use keys.
func TestRedundantIndexRemovalKeepsLookupPlans(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	for _, query := range []string{
		`SELECT scope_id FROM code_scopes WHERE workspace_id='w' AND repo_prefix='r' AND project_id='.'`,
		`SELECT * FROM import_bindings WHERE scope_id='s' AND project_id='.' AND file_path='a.go' ORDER BY start_line,start_col,binding_ordinal`,
	} {
		rows, err := s.db.Query(`EXPLAIN QUERY PLAN ` + query)
		require.NoError(t, err)
		var plans []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
			plans = append(plans, detail)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		require.Contains(t, strings.Join(plans, "\n"), "SEARCH")
		require.NotContains(t, strings.Join(plans, "\n"), "TEMP B-TREE")
	}
}

// TestEdgeRowIDReuseCleansCandidateSidecar verifies row-number reuse cannot retain stale candidates.
func TestEdgeRowIDReuseCleansCandidateSidecar(t *testing.T) {
	s, err := Open(":memory:")
	require.NoError(t, err)
	defer s.Close()
	var first, second int64
	require.NoError(t, s.db.QueryRow(`INSERT INTO edges(from_id,to_id,kind,meta) VALUES ('a','b','calls','{"candidate_evidence":[{"candidate_id":"old"}]}') RETURNING id`).Scan(&first))
	_, err = s.db.Exec(`DELETE FROM edges WHERE id=?`, first)
	require.NoError(t, err)
	require.NoError(t, s.db.QueryRow(`INSERT INTO edges(from_id,to_id,kind,meta) VALUES ('c','d','calls','{"candidate_evidence":[{"candidate_id":"new"}]}') RETURNING id`).Scan(&second))
	require.Equal(t, first, second)
	var target string
	require.NoError(t, s.db.QueryRow(`SELECT target_id FROM edge_candidate_targets WHERE edge_id=?`, second).Scan(&target))
	require.Equal(t, "new", target)
	var count int
	require.NoError(t, s.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='sqlite_sequence'`).Scan(&count))
	require.Zero(t, count)
}
