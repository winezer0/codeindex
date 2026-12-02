package graph_sqlite

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

const metadataLegacyNodeCountSQL = `SELECT COUNT(*) FROM nodes WHERE workspace_id=? AND repo_prefix=?`
const metadataLegacyEdgeCountSQL = `SELECT COUNT(*) FROM edges e JOIN nodes n ON n.id=e.from_id WHERE n.workspace_id=? AND n.repo_prefix=?`

// BenchmarkShadowMetadataCountQuery compares identical read-only snapshots without timing setup or source loading.
func BenchmarkShadowMetadataCountQuery(b *testing.B) {
	if testing.Short() {
		b.Skip("skipping explicit external metadata count benchmark in short mode")
	}
	path := os.Getenv("CODEINDEX_METADATA_BENCH_DB")
	if path == "" {
		b.Skip("requires explicit external fixed database for metadata query benchmark")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		b.Fatal(err)
	}
	uriPath := filepath.ToSlash(absolute)
	if filepath.VolumeName(absolute) != "" {
		uriPath = "/" + uriPath
	}
	uri := (&url.URL{Scheme: "file", Path: uriPath}).String() + "?mode=ro&_pragma=cache_size(-8192)&_pragma=mmap_size(268435456)&_pragma=temp_store(MEMORY)"
	for _, legacy := range []bool{true, false} {
		name := "Combined"
		if legacy {
			name = "Legacy"
		}
		b.Run(name, func(b *testing.B) { metadataCountBenchmark(b, uri, legacy) })
	}
}

// metadataCountBenchmark pins one read-only transaction and verifies every observed count against the old query pair.
func metadataCountBenchmark(b *testing.B, uri string, legacy bool) {
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		b.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	b.Cleanup(func() {
		if err := db.Close(); err != nil {
			b.Error(err)
		}
	})
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := tx.Rollback(); err != nil {
			b.Error(err)
		}
	})
	var workspace, repo string
	if err := tx.QueryRow(`SELECT workspace_id,repo_prefix FROM nodes LIMIT 1`).Scan(&workspace, &repo); err != nil {
		b.Fatal(err)
	}
	old := func() (int, int) {
		var nodes, edges int
		if err := tx.QueryRow(metadataLegacyNodeCountSQL, workspace, repo).Scan(&nodes); err != nil {
			b.Fatal(err)
		}
		if err := tx.QueryRow(metadataLegacyEdgeCountSQL, workspace, repo).Scan(&edges); err != nil {
			b.Fatal(err)
		}
		return nodes, edges
	}
	query := func() (int, int) {
		if legacy {
			return old()
		}
		var nodes, edges int
		if err := tx.QueryRow(shadowRepositoryCountsSQL, workspace, repo).Scan(&nodes, &edges); err != nil {
			b.Fatal(err)
		}
		return nodes, edges
	}
	expectedNodes, expectedEdges := old()
	nodes, edges := query()
	if nodes != expectedNodes || edges != expectedEdges {
		b.Fatalf("count mismatch: got %d/%d, expected %d/%d", nodes, edges, expectedNodes, expectedEdges)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		nodes, edges := query()
		if nodes != expectedNodes || edges != expectedEdges {
			b.Fatalf("count mismatch: got %d/%d, expected %d/%d", nodes, edges, expectedNodes, expectedEdges)
		}
	}
	b.StopTimer()
}
