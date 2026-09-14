// Package graph_sqlite implements a persistent version of the graph.Store interface backed by SQLite.
// It uses the pure-Go modernc.org/sqlite driver with zero CGO dependency, and shares
// the same conformance test suite as the in-memory store (see internal/graph/storetest).
//
// Hot-path queries are precompiled into prepared statements at Open and released together at Close.
// All write operations are serialized through a single Go-level mutex: SQLite internally serializes writes,
// and the extra lock avoids massive SQLITE_BUSY contention during concurrent multi-writer consistency tests;
// read operations under WAL mode can still execute concurrently without being blocked by the write lock.
//
// Node Meta dictionaries are uniformly serialized to JSON for storage (see meta_json.go);
// empty/nil metadata is stored as NULL, so the empty-metadata case incurs no extra row storage overhead.
//
// EdgeIdentityRevisions is maintained by an in-memory atomic counter: it aligns with the in-memory store's
// monotonic change marker and is used to detect changes in graph provenance information;
// the counter does not need to survive process restarts (the in-memory version resets on each New),
// so it is defined as valid only for the lifetime of the process.
package graph_sqlite

import (
	"github.com/winezer0/codeindex/graph/estimate"
	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.

// the disk backend doesn't have an in-memory footprint to report, so
// the contract (per Store interface comment) is "return what you can
// compute and callers treat the result as advisory". The conformance
// test only checks NodeCount.
const (
	perNodeByteEstimate = 256
	perEdgeByteEstimate = 128
)

// RepoMemoryEstimate estimates the memory footprint of a single repository, using a
// fixed byte estimate per node and per edge.
func (s *Store) RepoMemoryEstimate(repoPrefix string) estimate.RepoMemoryEstimate {
	var est estimate.RepoMemoryEstimate
	var n, e int
	if err := s.stmtRepoNodeCount.QueryRow(repoPrefix).Scan(&n); err != nil {
		return est
	}
	if err := s.stmtRepoEdgeCount.QueryRow(repoPrefix).Scan(&e); err != nil {
		return est
	}
	est.NodeCount = n
	est.EdgeCount = e
	est.NodeBytes = uint64(n) * perNodeByteEstimate
	est.EdgeBytes = uint64(e) * perEdgeByteEstimate
	return est
}

// AllRepoMemoryEstimates returns memory-footprint estimates for all repositories in bulk.
func (s *Store) AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate {
	out := map[string]estimate.RepoMemoryEstimate{}
	rows, err := s.stmtAllRepoCountsNodes.Query()
	if err != nil {
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			return out
		}
		est := out[repo]
		est.NodeCount = n
		est.NodeBytes = uint64(n) * perNodeByteEstimate
		out[repo] = est
	}
	_ = rows.Close()
	rows, err = s.stmtAllRepoCountsEdges.Query()
	if err != nil {
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			return out
		}
		est := out[repo]
		est.EdgeCount = n
		est.EdgeBytes = uint64(n) * perEdgeByteEstimate
		out[repo] = est
	}
	_ = rows.Close()
	return out
}

// lookupChunkSize bounds the number of parameters per SQL IN query.
// Modern SQLite defaults SQLITE_MAX_VARIABLE_NUMBER to 32766; this constant is set well
// below that threshold to keep execution plans stable and avoid parse anomalies from very
