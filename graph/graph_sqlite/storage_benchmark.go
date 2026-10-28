package graph_sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

const storageReadWindow = 2 * time.Millisecond

const storageSampleRangeError = "storage read samples must be between 1 and 1000"

// StorageReadBenchmark measures the initial read separately from repeated same-connection reads.
// It does not claim to evict operating-system caches or benchmark the full resolver pipeline.
type StorageReadBenchmark struct {
	BatchReads    int      `json:"batch_reads"`
	BatchWindowNS int64    `json:"batch_window_ns"`
	Name          string   `json:"name"`
	Samples       int      `json:"samples"`
	Rows          int      `json:"rows"`
	FirstNS       int64    `json:"first_ns"`
	Plan          []string `json:"plan"`
	P50NS         int64    `json:"p50_ns"`
	P95NS         int64    `json:"p95_ns"`
}

// MeasureStorageReads measures fixed representative reads against one consistent transaction.
func (s *Store) MeasureStorageReads(ctx context.Context, samples int) ([]StorageReadBenchmark, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if samples < 1 || samples > 1000 {
		return nil, fmt.Errorf(storageSampleRangeError)
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // read-only queries
	queries := []struct{ name, sql string }{
		{"nodes_by_name", `SELECT id FROM nodes WHERE name=(SELECT name FROM nodes LIMIT 1) LIMIT 100`},
		{"nodes_by_file", `SELECT id FROM nodes WHERE file_path=(SELECT file_path FROM nodes LIMIT 1) LIMIT 100`},
		{"edges_by_from", `SELECT to_id FROM edges WHERE from_id=(SELECT from_id FROM edges LIMIT 1) LIMIT 100`},
		{"edges_by_to", `SELECT from_id FROM edges WHERE to_id=(SELECT to_id FROM edges LIMIT 1) LIMIT 100`},
		{"edges_by_kind", `SELECT from_id FROM edges WHERE kind=(SELECT kind FROM edges LIMIT 1) LIMIT 100`},
		{"scope_by_repository", `SELECT scope_id FROM code_scopes WHERE (workspace_id,repo_prefix,project_id)=(SELECT workspace_id,repo_prefix,project_id FROM code_scopes LIMIT 1)`},
		{"imports_by_file", `SELECT import_path FROM import_bindings WHERE (scope_id,project_id,file_path)=(SELECT scope_id,project_id,file_path FROM import_bindings LIMIT 1) ORDER BY start_line,start_col,binding_ordinal`},
	}
	result := make([]StorageReadBenchmark, 0, len(queries))
	for _, query := range queries {
		item := StorageReadBenchmark{Name: query.name, Samples: samples}
		planRows, err := tx.QueryContext(ctx, `EXPLAIN QUERY PLAN `+query.sql)
		if err != nil {
			return nil, err
		}
		for planRows.Next() {
			var id, parent, unused int
			var detail string
			if err := planRows.Scan(&id, &parent, &unused, &detail); err != nil {
				_ = planRows.Close()
				return nil, err
			}
			item.Plan = append(item.Plan, detail)
		}
		planErr := planRows.Err()
		closeErr := planRows.Close()
		if planErr != nil {
			return nil, planErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		timings := make([]int64, 0, samples)
		started := time.Now()
		count, err := consumeStorageRead(ctx, tx, query.sql)
		if err != nil {
			return nil, err
		}
		item.FirstNS = time.Since(started).Nanoseconds()
		item.Rows = count
		item.BatchWindowNS = storageReadWindow.Nanoseconds()
		for sample := 0; sample < samples; sample++ {
			elapsed, reads, err := measureStorageReadBatch(ctx, tx, query.sql)
			if err != nil {
				return nil, err
			}
			item.BatchReads += reads
			timings = append(timings, elapsed)
		}

		sort.Slice(timings, func(i, j int) bool { return timings[i] < timings[j] })
		item.P50NS = timings[(samples*50+99)/100-1]
		item.P95NS = timings[(samples*95+99)/100-1]
		result = append(result, item)
	}
	return result, tx.Commit()
}

// consumeStorageRead drains one result so timings include row iteration and driver cleanup.
func consumeStorageRead(ctx context.Context, tx *sql.Tx, query string) (int, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return 0, err
	}
	count := 0
	for rows.Next() {
		count++
	}
	err = rows.Err()
	closeErr := rows.Close()
	if err != nil {
		return 0, err
	}
	return count, closeErr
}

// measureStorageReadBatch amortizes coarse Windows clock ticks over a minimum timing window.
func measureStorageReadBatch(ctx context.Context, tx *sql.Tx, query string) (int64, int, error) {
	started := time.Now()
	reads := 0
	for reads == 0 || time.Since(started) < storageReadWindow {
		if _, err := consumeStorageRead(ctx, tx, query); err != nil {
			return 0, 0, err
		}
		reads++
	}
	return time.Since(started).Nanoseconds() / int64(reads), reads, nil
}
