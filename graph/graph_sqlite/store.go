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
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"

	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.
type Store struct {
	db *sql.DB // native sqlite database handle

	// dbPath is the on-disk sqlite file path, used for disk-usage metric collection;
	// the WAL prewrite-log watermark metric is exposed on the service health interface
	// to help observe unbounded log growth filling the disk.
	dbPath string

	// writeMu serializes all modification operations.
	// SQLite internally serializes writes; the extra Go-level lock converts a flood of
	// SQLITE_BUSY waits into a single mutex wait, keeping concurrent consistency-test results stable and predictable.
	writeMu          sync.Mutex
	resolutionGate   chan struct{}
	shadowTx         *sql.Tx
	shadowErr        error
	shadowInsertNode *sql.Stmt
	shadowInsertEdge *sql.Stmt

	edgeIdentityRevs atomic.Int64 // monotonic edge-provenance change counter, in-memory atomic

	// WAL prewrite-log background loop lifecycle control.
	// In WAL mode COMMIT only appends to the -wal file; page migration into the main DB and -wal
	// file reuse require a checkpoint. SQLite's default passive auto-checkpoint only reuses the
	// -wal file in place and never shrinks it; under sustained writes with long-lived read
	// connections (connection pool + external processes holding the DB) the -wal file keeps
	// inflating and stays at a high watermark.
	// runCheckpointLoop periodically runs `PRAGMA wal_checkpoint(TRUNCATE)` to drain the log into
	// the main DB and truncate the file; in-memory DBs have no WAL, so this field is nil.
	stopCheckpoint chan struct{} // Close sends the stop signal to terminate the loop
	checkpointDone chan struct{} // closed after the loop exits, used to synchronize waiting for loop end
	stopOnce       sync.Once     // makes stopping the WAL loop idempotent; repeated Close calls don't re-execute

	// precompiled SQL prepared statements: compiled once at Open, released together at Close.
	stmtInsertNode         *sql.Stmt
	stmtGetNode            *sql.Stmt
	stmtGetNodeByQual      *sql.Stmt
	stmtFindByName         *sql.Stmt
	stmtFindByNameInRepo   *sql.Stmt
	stmtFileNodes          *sql.Stmt
	stmtRepoNodes          *sql.Stmt
	stmtAllNodes           *sql.Stmt
	stmtNodeCount          *sql.Stmt
	stmtRepoPrefixes       *sql.Stmt
	stmtRepoStatsNodes     *sql.Stmt
	stmtRepoStatsEdges     *sql.Stmt
	stmtRepoNodeCount      *sql.Stmt
	stmtRepoEdgeCount      *sql.Stmt
	stmtAllRepoCountsNodes *sql.Stmt
	stmtAllRepoCountsEdges *sql.Stmt
	stmtStatsByKind        *sql.Stmt
	stmtStatsByLanguage    *sql.Stmt

	stmtInsertEdge       *sql.Stmt
	stmtOutEdges         *sql.Stmt
	stmtInEdges          *sql.Stmt
	stmtRepoEdges        *sql.Stmt
	stmtAllEdges         *sql.Stmt
	stmtEdgeCount        *sql.Stmt
	stmtRemoveEdge       *sql.Stmt
	stmtUpdateEdgeOrigin *sql.Stmt
	stmtUpdateEdgeAttrs  *sql.Stmt
	stmtSelectEdgeOrigin *sql.Stmt
	stmtDeleteEdgeByKey  *sql.Stmt

	stmtSelectFileNodeIDs *sql.Stmt
	stmtSelectRepoNodeIDs *sql.Stmt
	stmtDeleteNodeByFile  *sql.Stmt
	stmtDeleteNodeByRepo  *sql.Stmt
}

// Compile-time static assertion: *Store fully implements graph_store.Store.
var _ graph_store.Store = (*Store)(nil)

// BackendName identifies the SQLite graph backend.
func (s *Store) BackendName() string { return "sqlite" }

// Open creates/opens the SQLite database at the given path, runs schema migrations,
// and precompiles all hot-path prepared statements.
// WAL prewrite-log and synchronous=NORMAL are enabled by default, balancing write throughput
// with durability — the standard configuration for embedded SQLite under heavy write load.
// Passing ":memory:" opens an in-process temporary in-memory DB, suitable for unit tests
// that do not need on-disk persistence.
func Open(path string) (*Store, error) {
	return open(path, false)
}

// OpenReadOnly opens an existing codeindex database without running migrations
// or creating a second database/sql connection in the caller. The immutable
// SQLite URI prevents accidental writes while keeping the same ContextReader methods.
func OpenReadOnly(path string) (*Store, error) {
	return open(path, true)
}

func open(path string, readOnly bool) (*Store, error) {
	// Pragmas: WAL + synchronous=NORMAL is the standard write-heavy
	// embedded tradeoff. cache_size(-32768) gives each pooled connection a
	// 32 MiB page cache; temp_store(MEMORY) keeps GROUP BY / ORDER BY scratch
	// off disk; mmap_size(256 MiB) lets reads fault pages straight from the
	// OS page cache instead of copying through SQLite's. These materially
	// speed the resolver/query phases on a large graph.
	//
	// journal_size_limit(64 MiB) caps the -wal high-water mark: after any
	// checkpoint SQLite truncates the WAL back down to this size instead of
	// leaving it at whatever it grew to. Without it the WAL only ratchets
	// up (a passive checkpoint reuses the file in place, never shrinking
	// it), which is how a 535 MB DB ends up with an 11 GB -wal. This bounds
	// the file even between the explicit TRUNCATE checkpoints runCheckpointLoop
	// issues, and even if that loop is not running.
	dsn := path + "?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(OFF)&_pragma=cache_size(-32768)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)&_pragma=journal_size_limit(67108864)"
	if readOnly {
		dsn = "file:" + path + "?immutable=1&_pragma=cache_size(-32768)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}
	// Pool up to NumCPU connections so the resolver's parallel
	// worker fan-out (NumCPU goroutines doing FindNodesByName /
	// GetNode / GetOutEdges concurrently) doesn't serialise through
	// a single connection — the dominant gap between the SQLite and
	// bbolt backends on the bench's resolver stage was exactly that.
	// SQLite's WAL mode allows concurrent readers across multiple
	// connections; writes still serialise via writeMu on the Go
	// side, then via SQLite's internal write lock. Every connection
	// the pool opens picks up the journal-mode / synchronous /
	// busy-timeout pragmas from the DSN above, so we don't need to
	// pin one connection to "remember" them.
	if strings.Contains(path, ":memory:") {
		// Each SQLite :memory: connection owns a different database. Keep the
		// pool single-connection so concurrent readers see the same graph.
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(runtime.NumCPU())
	}

	if !readOnly {
		if _, err := db.Exec(schemaSQL); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite schema: %w", err)
		}
		// Add the promoted node columns to databases created before they
		// existed (CREATE TABLE IF NOT EXISTS won't alter an existing table).
		// Must run before prepare(), whose node INSERT references them.
		if err := ensureNodeColumns(db); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite node columns: %w", err)
		}
		if err := ensureNodeQualIndex(db); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite node qual index: %w", err)
		}
		if err := ensureEdgeColumns(db); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite edge columns: %w", err)
		}
		if err := ensureSearchIndex(db); err != nil {
			_ = db.Close()
			return nil, err
		}
	} else if err := requireCodeindexSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	s := &Store{db: db, dbPath: path, resolutionGate: make(chan struct{}, 1)}
	s.resolutionGate <- struct{}{}
	if err := s.prepare(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite prepare: %w", err)
	}
	// In-memory databases have no WAL file to drain, so the periodic
	// checkpoint is pointless there (and would leak a goroutine per
	// short-lived test store). Only run it for on-disk stores.
	if !readOnly && !strings.Contains(path, ":memory:") {
		s.stopCheckpoint = make(chan struct{})
		s.checkpointDone = make(chan struct{})
		go s.runCheckpointLoop(walCheckpointInterval)
	}
	return s, nil
}

func requireCodeindexSchema(db *sql.DB) error {
	for _, table := range []string{"nodes", "edges", "repo_index_state", "node_search_fts", "search_index_meta"} {
		var name string
		err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=? LIMIT 1", table).Scan(&name)
		if err != nil || name != table {
			return fmt.Errorf("sqlite schema: required table %s not found", table)
		}
	}
	var version int
	if err := db.QueryRow(`SELECT version FROM search_index_meta LIMIT 1`).Scan(&version); err != nil {
		return fmt.Errorf("sqlite schema: search index version is unavailable: %w", err)
	}
	if version != searchIndexVersion {
		return fmt.Errorf("sqlite schema: unsupported search index version %d, want %d", version, searchIndexVersion)
	}
	return nil
}

// walCheckpointInterval is the period for runCheckpointLoop to periodically flush and
// truncate the WAL log — 5 minutes. Under steady write load it bounds the log volume
// without triggering checkpoints so often that performance suffers; the DSN journal_size_limit
// caps how far the log can inflate between two checkpoints.
const walCheckpointInterval = 5 * time.Minute

// runCheckpointLoop runs a background loop that periodically executes a truncating WAL checkpoint
// and exits on a stop signal. Best-effort: when a read/write holds the log and it cannot be fully
// drained, only the truncatable portion is written and the next cycle retries.
func (s *Store) runCheckpointLoop(interval time.Duration) {
	defer close(s.checkpointDone)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCheckpoint:
			return
		case <-ticker.C:
			_ = s.CheckpointWAL()
		}
	}
}

// CheckpointWAL manually executes PRAGMA wal_checkpoint(TRUNCATE), draining the entire
// prewrite log into the main DB and truncating the -wal file to zero size.
// SQLite's default passive checkpoint only reuses log space without reclaiming disk;
// TRUNCATE mode releases the disk space. Exposed externally to support graceful shutdown
// flows and ops commands that force a manual flush; also called periodically by the background
// timer. Executes without the write lock — SQLite internally coordinates the checkpoint with writes.
func (s *Store) CheckpointWAL() error {
	_, err := s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return err
}

// stopCheckpointLoop sends the stop signal and blocks until the WAL background loop has
// fully exited, guaranteeing no in-flight checkpoint transaction exists before Close.
// Idempotent: repeated calls have no side effects.
func (s *Store) stopCheckpointLoop() {
	s.stopOnce.Do(func() {
		if s.stopCheckpoint != nil {
			close(s.stopCheckpoint)
			<-s.checkpointDone
		}
	})
}

// Close shuts down all prepared statements and the underlying sql.DB handle.
// It stops the WAL background loop first, then runs one final truncating checkpoint so the
// graceful shutdown reclaims WAL disk space and leaves no inflated log file behind.
func (s *Store) Close() error {
	s.stopCheckpointLoop()
	if s.checkpointDone != nil { // on-disk store: drain the WAL one last time
		_ = s.CheckpointWAL()
	}
	stmts := []*sql.Stmt{
		s.stmtInsertNode, s.stmtGetNode, s.stmtGetNodeByQual,
		s.stmtFindByName, s.stmtFindByNameInRepo,
		s.stmtFileNodes, s.stmtRepoNodes,
		s.stmtAllNodes, s.stmtNodeCount, s.stmtRepoPrefixes,
		s.stmtRepoStatsNodes, s.stmtRepoStatsEdges,
		s.stmtRepoNodeCount, s.stmtRepoEdgeCount,
		s.stmtAllRepoCountsNodes, s.stmtAllRepoCountsEdges,
		s.stmtStatsByKind, s.stmtStatsByLanguage,
		s.stmtInsertEdge, s.stmtOutEdges, s.stmtInEdges,
		s.stmtRepoEdges,
		s.stmtAllEdges, s.stmtEdgeCount, s.stmtRemoveEdge,
		s.stmtUpdateEdgeOrigin, s.stmtUpdateEdgeAttrs, s.stmtSelectEdgeOrigin, s.stmtDeleteEdgeByKey,
		s.stmtSelectFileNodeIDs, s.stmtSelectRepoNodeIDs,
		s.stmtDeleteNodeByFile, s.stmtDeleteNodeByRepo,
	}
	for _, st := range stmts {
		if st != nil {
			_ = st.Close()
		}
	}
	return s.db.Close()
}

// prepare precompiles all node, edge, stats, and delete SQL prepared statements
// and stores them in the corresponding Store fields.
func (s *Store) prepare() error {
	var err error
	prep := func(out **sql.Stmt, q string) {
		if err != nil {
			return
		}
		var st *sql.Stmt
		st, err = s.db.Prepare(q)
		if err != nil {
			err = fmt.Errorf("prepare %q: %w", q, err)
			return
		}
		*out = st
	}

	const nodeCols = lookupNodeCols

	prep(&s.stmtInsertNode,
		`INSERT OR REPLACE INTO nodes (`+nodeCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	prep(&s.stmtGetNode,
		`SELECT `+nodeCols+` FROM nodes WHERE id = ?`)
	prep(&s.stmtGetNodeByQual,
		`SELECT `+nodeCols+` FROM nodes WHERE qual_name = ? LIMIT 1`)
	prep(&s.stmtFindByName,
		`SELECT `+nodeCols+` FROM nodes WHERE name = ?`)
	prep(&s.stmtFindByNameInRepo,
		`SELECT `+nodeCols+` FROM nodes WHERE name = ? AND repo_prefix = ?`)
	prep(&s.stmtFileNodes,
		`SELECT `+nodeCols+` FROM nodes WHERE file_path = ?`)
	prep(&s.stmtRepoNodes,
		`SELECT `+nodeCols+` FROM nodes WHERE repo_prefix = ?`)
	prep(&s.stmtAllNodes,
		`SELECT `+nodeCols+` FROM nodes`)
	prep(&s.stmtNodeCount,
		`SELECT COUNT(*) FROM nodes`)
	prep(&s.stmtRepoPrefixes,
		`SELECT DISTINCT repo_prefix FROM nodes WHERE repo_prefix <> ''`)

	prep(&s.stmtRepoStatsNodes,
		`SELECT repo_prefix, kind, language, COUNT(*) FROM nodes WHERE repo_prefix <> '' GROUP BY repo_prefix, kind, language`)
	prep(&s.stmtRepoStatsEdges,
		`SELECT n.repo_prefix, COUNT(*)
		 FROM edges e
		 JOIN nodes n ON n.id = e.from_id
		 WHERE n.repo_prefix <> ''
		 GROUP BY n.repo_prefix`)
	prep(&s.stmtRepoNodeCount,
		`SELECT COUNT(*) FROM nodes WHERE repo_prefix = ?`)
	prep(&s.stmtRepoEdgeCount,
		`SELECT COUNT(*)
		 FROM edges e
		 JOIN nodes n ON n.id = e.from_id
		 WHERE n.repo_prefix = ?`)
	prep(&s.stmtAllRepoCountsNodes,
		`SELECT repo_prefix, COUNT(*) FROM nodes WHERE repo_prefix <> '' GROUP BY repo_prefix`)
	prep(&s.stmtAllRepoCountsEdges,
		`SELECT n.repo_prefix, COUNT(*)
		 FROM edges e
		 JOIN nodes n ON n.id = e.from_id
		 WHERE n.repo_prefix <> ''
		 GROUP BY n.repo_prefix`)

	prep(&s.stmtStatsByKind,
		`SELECT kind, COUNT(*) FROM nodes GROUP BY kind`)
	prep(&s.stmtStatsByLanguage,
		`SELECT language, COUNT(*) FROM nodes GROUP BY language`)

	const edgeCols = `from_id, to_id, kind, source, file_path, line, confidence, confidence_label, origin, cross_repo, via, meta`

	prep(&s.stmtInsertEdge,
		`INSERT OR IGNORE INTO edges (`+edgeCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`)
	prep(&s.stmtOutEdges,
		`SELECT `+edgeCols+` FROM edges WHERE from_id = ?`)
	prep(&s.stmtInEdges,
		`SELECT `+edgeCols+` FROM edges WHERE to_id = ?`)
	prep(&s.stmtRepoEdges,
		`SELECT e.from_id, e.to_id, e.kind, e.source, e.file_path, e.line,
		        e.confidence, e.confidence_label, e.origin,
		        e.cross_repo, e.via, e.meta
		   FROM edges e
		   JOIN nodes n ON n.id = e.from_id
		  WHERE n.repo_prefix = ?`)
	prep(&s.stmtAllEdges,
		`SELECT `+edgeCols+` FROM edges`)
	prep(&s.stmtEdgeCount,
		`SELECT COUNT(*) FROM edges`)
	prep(&s.stmtRemoveEdge,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ?`)

	prep(&s.stmtSelectEdgeOrigin,
		`SELECT origin FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)
	prep(&s.stmtUpdateEdgeOrigin,
		`UPDATE edges SET origin = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)
	prep(&s.stmtUpdateEdgeAttrs,
		`UPDATE edges SET confidence = ?, confidence_label = ?, origin = ?, via = ?, meta = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)
	prep(&s.stmtDeleteEdgeByKey,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ?`)

	prep(&s.stmtSelectFileNodeIDs,
		`SELECT id FROM nodes WHERE file_path = ?`)
	prep(&s.stmtSelectRepoNodeIDs,
		`SELECT id FROM nodes WHERE repo_prefix = ?`)
	prep(&s.stmtDeleteNodeByFile,
		`DELETE FROM nodes WHERE file_path = ?`)
	prep(&s.stmtDeleteNodeByRepo,
		`DELETE FROM nodes WHERE repo_prefix = ?`)

	return err
}

// encodeMeta / decodeMeta live in meta_json.go (JSON codec + the
// metaWire typed DTO + the legacy-gob dual-read fallback).

// -- row scanners ---------------------------------------------------------

// scanNode scans a single query row and deserializes it into a basetypes.Node,
// decoding the JSON meta blob and restoring promoted columns.
func scanNode(scanner interface {
	Scan(...any) error
}) (*basetypes.Node, error) {
	var (
		n             basetypes.Node
		metaBlob      []byte
		sig, vis, doc sql.NullString
		argCount      sql.NullInt64
	)
	err := scanner.Scan(
		&n.ID, &n.Kind, &n.Name, &n.QualName, &n.FilePath,
		&n.StartLine, &n.StartCol, &n.EndLine, &n.EndCol, &n.Language, &n.Source,
		&n.RepoPrefix, &n.PkgName, &n.WorkspaceID, &n.ProjectID, &n.TypeName, &n.Ecosys, &argCount,
		&sig, &vis, &doc, &metaBlob,
	)
	if err != nil {
		return nil, err
	}
	if argCount.Valid {
		value := int(argCount.Int64)
		n.ArgCount = &value
	}
	if len(metaBlob) > 0 {
		m, derr := decodeMeta(metaBlob)
		if derr != nil {
			return nil, derr
		}
		n.Meta = m
	}
	// Restore the promoted columns into Meta. They are authoritative for
	// rows written after the promotion; a NULL column (legacy gob rows)
	// is left alone so the blob-carried value survives.
	restorePromotedMeta(&n, sig, vis, doc)
	return &n, nil
}

// scanEdge scans a single row and deserializes it into a basetypes.Edge,
// decoding the edge JSON meta blob and converting the cross_repo integer flag to a bool.
func scanEdge(scanner interface {
	Scan(...any) error
}) (*basetypes.Edge, error) {
	var (
		e         basetypes.Edge
		metaBlob  []byte
		crossRepo int64
	)
	err := scanner.Scan(
		&e.From, &e.To, &e.Kind, &e.Source, &e.SourceFile, &e.Line,
		&e.Confidence, &e.ConfidenceLabel, &e.Origin,
		&crossRepo, &e.Via, &metaBlob,
	)
	if err != nil {
		return nil, err
	}
	e.CrossRepo = crossRepo != 0
	if len(metaBlob) > 0 {
		m, derr := decodeMeta(metaBlob)
		if derr != nil {
			return nil, derr
		}
		e.Meta = m
	}
	return &e, nil
}

// -- writes ---------------------------------------------------------------

// AddNode inserts or overwrites a single node, idempotent on ID — re-adding the same ID
// overwrites, matching the in-memory store's behaviour. Cross-service proxy nodes represent
// transient remote state and are skipped; the insert runs under the global write lock.
func (s *Store) addNodeContext(ctx context.Context, n *basetypes.Node) error {
	if n == nil || n.ID == "" {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.insertNodeLocked(ctx, s.stmtInsertNode, n); err != nil {
		return err
	}
	return contextErr(ctx)
}

// insertNodeLocked is the low-level node-insert logic: encodes meta, extracts promoted
// columns, and executes INSERT OR REPLACE. Must hold the write lock.
func (s *Store) insertNodeLocked(ctx context.Context, stmt *sql.Stmt, n *basetypes.Node) error {
	basetypes.NormalizeNodeLocation(n)
	sig, vis, doc, blobMeta := extractPromotedMeta(n.Meta)
	metaBlob, err := encodeMeta(blobMeta)
	if err != nil {
		return err
	}
	_, err = stmt.ExecContext(ctx,
		n.ID, string(n.Kind), n.Name, n.QualName, n.FilePath,
		n.StartLine, n.StartCol, n.EndLine, n.EndCol, n.Language, n.Source,
		n.RepoPrefix, n.PkgName, n.WorkspaceID, n.ProjectID, n.TypeName, n.Ecosys, n.ArgCount,
		sig, vis, doc, metaBlob,
	)
	return err
}

// AddEdge inserts a single edge, idempotent on the logical key (from,to,kind,file_path,line) —
// repeated calls do not create duplicate rows. Transient edges to proxy nodes are skipped;
// the insert runs under the write lock via INSERT OR IGNORE.
func (s *Store) addEdgeContext(ctx context.Context, e *basetypes.Edge) error {
	if e == nil {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	e.NormalizeEdge()
	basetypes.NormalizeEdgeLocation(e)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.insertEdgeLocked(ctx, s.stmtInsertEdge, e); err != nil {
		return err
	}
	return contextErr(ctx)
}

// insertEdgeLocked is the low-level edge-insert logic: serializes edge meta, converts the
// cross-repo bool flag to an integer, and executes the insert. Must hold the write lock.
func (s *Store) insertEdgeLocked(ctx context.Context, stmt *sql.Stmt, e *basetypes.Edge) error {
	e.NormalizeEdge()
	basetypes.NormalizeEdgeLocation(e)
	metaBlob, err := encodeMeta(e.Meta)
	if err != nil {
		return err
	}
	var crossRepo int64
	if e.CrossRepo {
		crossRepo = 1
	}
	_, err = stmt.ExecContext(ctx,
		e.From, e.To, string(e.Kind), e.Source, e.SourceFile, e.Line,
		e.Confidence, e.ConfidenceLabel, e.Origin,
		crossRepo, e.Via, metaBlob,
	)
	return err
}

// AddBatch transactionally inserts nodes and edges in bulk, yielding 10–100× index-write
// performance over per-row commits. A single transaction batches all inserts, filters out
// proxy nodes / transient proxy edges, and commits once at the end.
func (s *Store) addBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if len(nodes) == 0 && len(edges) == 0 {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	commit := false
	defer func() {
		if !commit {
			_ = tx.Rollback()
		}
	}()

	insertNode := tx.Stmt(s.stmtInsertNode)
	defer func() { _ = insertNode.Close() }()
	insertEdge := tx.Stmt(s.stmtInsertEdge)
	defer func() { _ = insertEdge.Close() }()

	for _, n := range nodes {
		if n == nil || n.ID == "" {
			continue
		}
		if err := s.insertNodeLocked(ctx, insertNode, n); err != nil {
			return err
		}
	}
	for _, e := range edges {
		if e == nil {
			continue
		}
		if err := s.insertEdgeLocked(ctx, insertEdge, e); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	commit = true
	return contextErr(ctx)
}

// SetEdgeProvenance updates the edge's provenance origin field and increments the change
// counter when the origin actually changes. Looks up the stored origin first to avoid a
// mistaken update based on an in-memory copy; runs the UPDATE under the write lock and
// returns whether a change was made.
func (s *Store) setEdgeProvenanceContext(ctx context.Context, e *basetypes.Edge, newOrigin string) (bool, error) {
	if e == nil {
		return false, contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return false, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	// Look up the stored origin -- the caller-supplied *Edge may be a
	// detached copy whose Origin already matches newOrigin even though
	// the row still has the old value.
	var storedOrigin string
	row := s.stmtSelectEdgeOrigin.QueryRowContext(ctx, e.From, e.To, string(e.Kind), e.SourceFile, e.Line)
	if err := row.Scan(&storedOrigin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if storedOrigin == newOrigin {
		return false, nil
	}
	if _, err := s.stmtUpdateEdgeOrigin.ExecContext(ctx, newOrigin, e.From, e.To, string(e.Kind), e.SourceFile, e.Line); err != nil {
		return false, err
	}
	// Reflect the change on the caller's struct, mirroring the
	// in-memory store which mutates the in-graph *Edge in place.
	e.Origin = newOrigin
	s.edgeIdentityRevs.Add(1)
	return true, contextErr(ctx)
}

// PersistEdgeAttributes persists all mutable edge attributes: confidence, label, provenance,
// via, and meta. Updates the full row matched by the edge's complete logical key; silently
// ignores when no matching row exists. Used to land complete provenance information durably.
func (s *Store) persistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	if e == nil {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	metaBlob, err := encodeMeta(e.Meta)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.stmtUpdateEdgeAttrs.ExecContext(ctx,
		e.Confidence, e.ConfidenceLabel, e.Origin, e.Via, metaBlob,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line,
	); err != nil {
		return err
	}
	return contextErr(ctx)
}

// ReindexEdge rebuilds a single edge after its target node ID changes: deletes the old
// primary-key row and inserts the new-key edge, keeping unique-constraint semantics fully
// aligned with the in-memory store.
func (s *Store) reindexEdgeContext(ctx context.Context, e *basetypes.Edge, oldTo string) error {
	if e == nil || oldTo == e.To {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if _, err := s.stmtDeleteEdgeByKey.ExecContext(ctx, e.From, oldTo, string(e.Kind), e.SourceFile, e.Line); err != nil {
		return err
	}
	if err := s.insertEdgeLocked(ctx, s.stmtInsertEdge, e); err != nil {
		return err
	}
	return contextErr(ctx)
}

// reindexChunkSize bounds the number of edge re-binds per BEGIN/COMMIT.
// Same shape as the bbolt sibling: large enough to amortise the
// per-tx overhead (BEGIN+COMMIT plus WAL fsync) but small enough that
// the WAL doesn't balloon and a crash mid-batch only loses ≤chunk
// mutations.
const reindexChunkSize = 5000

// ReindexEdges rebuilds multiple edges in bulk, executing in chunked transactions of
// reindexChunkSize to substantially reduce the transaction overhead of large edge mutations.
func (s *Store) reindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if len(batch) == 0 {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	for i := 0; i < len(batch); i += reindexChunkSize {
		end := minInt(i+reindexChunkSize, len(batch))
		chunk := batch[i:end]
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		delStmt := tx.Stmt(s.stmtDeleteEdgeByKey)
		insStmt := tx.Stmt(s.stmtInsertEdge)
		for _, r := range chunk {
			if r.Edge == nil || r.OldTo == r.Edge.To {
				continue
			}
			if _, err := delStmt.ExecContext(ctx, r.Edge.From, r.OldTo, string(r.Edge.Kind), r.Edge.SourceFile, r.Edge.Line); err != nil {
				_ = tx.Rollback()
				return err
			}
			if err := s.insertEdgeLocked(ctx, insStmt, r.Edge); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return contextErr(ctx)
}

// SetEdgeProvenanceBatch updates provenance for multiple edges in bulk, executing in chunked
// transactions, counting the total number of edges that actually changed and incrementing the
// global change counter.
func (s *Store) setEdgeProvenanceBatchContext(ctx context.Context, batch []graph_store.EdgeProvenanceUpdate) (int, error) {
	if len(batch) == 0 {
		return 0, contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	totalChanged := 0
	for i := 0; i < len(batch); i += reindexChunkSize {
		end := minInt(i+reindexChunkSize, len(batch))
		chunk := batch[i:end]
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return totalChanged, err
		}
		selStmt := tx.Stmt(s.stmtSelectEdgeOrigin)
		updStmt := tx.Stmt(s.stmtUpdateEdgeOrigin)
		chunkChanged := 0
		for _, u := range chunk {
			if u.Edge == nil {
				continue
			}
			var storedOrigin string
			row := selStmt.QueryRowContext(ctx, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line)
			if err := row.Scan(&storedOrigin); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				_ = tx.Rollback()
				return totalChanged, err
			}
			if storedOrigin == u.NewOrigin {
				continue
			}
			if _, err := updStmt.ExecContext(ctx, u.NewOrigin, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line); err != nil {
				_ = tx.Rollback()
				return totalChanged, err
			}
			u.Edge.Origin = u.NewOrigin
			chunkChanged++
		}
		if err := tx.Commit(); err != nil {
			return totalChanged, err
		}
		if chunkChanged > 0 {
			s.edgeIdentityRevs.Add(int64(chunkChanged))
		}
		totalChanged += chunkChanged
	}
	return totalChanged, contextErr(ctx)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RemoveEdge deletes all edges matching the given from, to, and kind; returns whether any
// rows were deleted.
func (s *Store) removeEdgeContext(ctx context.Context, from, to string, kind basetypes.EdgeKind) (bool, error) {
	if err := contextErr(ctx); err != nil {
		return false, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	res, err := s.stmtRemoveEdge.ExecContext(ctx, from, to, string(kind))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, contextErr(ctx)
}

// EvictFile evicts all data for a single file: deletes every node in the file and every edge
// touching one of those nodes; returns the counts of removed nodes and edges.
func (s *Store) evictFileContext(ctx context.Context, filePath string) (nodesRemoved, edgesRemoved int, err error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.evictByScopeLocked(ctx, s.stmtSelectFileNodeIDs, s.stmtDeleteNodeByFile, filePath)
}

// EvictRepo evicts all data for a given repository: deletes every node and its edges under
// the repo prefix; returns the removal counts.
func (s *Store) evictRepoContext(ctx context.Context, repoPrefix string) (nodesRemoved, edgesRemoved int, err error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	nodesRemoved, edgesRemoved, err = clearRepoDataTxContext(ctx, tx, repoPrefix)
	if err != nil {
		_ = tx.Rollback()
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return nodesRemoved, edgesRemoved, contextErr(ctx)
}

// clearRepoDataTx removes all generated repository data while retaining
// user-configured import bindings. It must run inside the caller's
// transaction so graph replacement is all-or-nothing.
func clearRepoDataTxContext(ctx context.Context, tx *sql.Tx, repoPrefix string) (nodesRemoved, edgesRemoved int, err error) {
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE repo_prefix = ?`, repoPrefix).Scan(&nodesRemoved); err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE repo_prefix = ?) OR to_id IN (SELECT id FROM nodes WHERE repo_prefix = ?)`, repoPrefix, repoPrefix).Scan(&edgesRemoved); err != nil {
		return 0, 0, err
	}
	deletes := []struct {
		query string
		args  []any
	}{
		{`DELETE FROM import_bindings WHERE repo_prefix = ? AND resolution_source <> ?`, []any{repoPrefix, basetypes.ImportBindingSourceUserConfig}},
		{`DELETE FROM file_mtimes WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM constant_values WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM ref_facts WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM churn_enrichment WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM coverage_enrichment WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM release_enrichment WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM blame_enrichment WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM repo_index_state WHERE repo_prefix = ?`, []any{repoPrefix}},
		{`DELETE FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE repo_prefix = ?) OR to_id IN (SELECT id FROM nodes WHERE repo_prefix = ?)`, []any{repoPrefix, repoPrefix}},
		{`DELETE FROM nodes WHERE repo_prefix = ?`, []any{repoPrefix}},
	}
	for _, item := range deletes {
		if _, err = tx.ExecContext(ctx, item.query, item.args...); err != nil {
			return 0, 0, err
		}
	}
	return nodesRemoved, edgesRemoved, nil
}

// evictByScopeLocked is the shared file/repo eviction logic: queries all node IDs in scope,
// batch-deletes touching edges, then deletes the nodes. Must hold the write lock.
func (s *Store) evictByScopeLocked(ctx context.Context, selectIDs, deleteNodes *sql.Stmt, scope string) (int, int, error) {
	rows, err := selectIDs.QueryContext(ctx, scope)
	if err != nil {
		return 0, 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return 0, 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return 0, 0, err
	}
	_ = rows.Close()
	if len(ids) == 0 {
		return 0, 0, nil
	}

	// Delete every edge touching one of these nodes. We run a single
	// DELETE per node id to avoid bumping into SQLite's bound-variable
	// limit on big batches; under the write lock this is a
	// straight-line walk.
	var edgesRemoved int
	for _, id := range ids {
		res, err := s.db.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ? OR to_id = ?`, id, id)
		if err != nil {
			return 0, edgesRemoved, err
		}
		if n, err := res.RowsAffected(); err == nil {
			edgesRemoved += int(n)
		} else {
			return 0, edgesRemoved, err
		}
	}

	res, err := deleteNodes.ExecContext(ctx, scope)
	if err != nil {
		return 0, edgesRemoved, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, edgesRemoved, err
	}
	return int(n), edgesRemoved, contextErr(ctx)
}

// -- reads ---------------------------------------------------------------

// GetNode looks up a single node by its unique ID; returns nil if not found.
func (s *Store) getNode(id string) *basetypes.Node {
	row := s.stmtGetNode.QueryRow(id)
	n, err := scanNode(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		panicOnFatal(err)
		return nil
	}
	return n
}

// GetNodeByQualName looks up the unique node by its fully-qualified name; returns nil if none.
func (s *Store) getNodeByQualName(qualName string) *basetypes.Node {
	if qualName == "" {
		return nil
	}
	row := s.stmtGetNodeByQual.QueryRow(qualName)
	n, err := scanNode(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		panicOnFatal(err)
		return nil
	}
	return n
}

// FindNodesByName queries all nodes matching the given name.
func (s *Store) findNodesByName(name string) []*basetypes.Node {
	return s.queryNodesStmt(s.stmtFindByName, name)
}

// FindNodesByNameInRepo queries nodes matching the name within a given repository.
func (s *Store) findNodesByNameInRepo(name, repoPrefix string) []*basetypes.Node {
	return s.queryNodesStmt(s.stmtFindByNameInRepo, name, repoPrefix)
}

// GetFileNodes queries all nodes within a single file.
func (s *Store) getFileNodes(filePath string) []*basetypes.Node {
	return s.queryNodesStmt(s.stmtFileNodes, filePath)
}

// GetRepoNodes queries all nodes under a given repository prefix.
func (s *Store) getRepoNodes(repoPrefix string) []*basetypes.Node {
	return s.queryNodesStmt(s.stmtRepoNodes, repoPrefix)
}

// AllNodes queries every node in the store (full table scan).
func (s *Store) allNodes() []*basetypes.Node {
	return s.queryNodesStmt(s.stmtAllNodes)
}

// queryNodes is the generic node-query wrapper: takes a prepared statement and args,
// scans all rows, and assembles them into a node slice.
func (s *Store) queryNodesStmt(stmt *sql.Stmt, args ...any) []*basetypes.Node {
	rows, err := stmt.Query(args...)
	if err != nil {
		panicOnFatal(err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			panicOnFatal(err)
			return out
		}
		out = append(out, n)
	}
	return out
}

// GetOutEdges queries all outgoing edges of a node.
func (s *Store) getOutEdges(nodeID string) []*basetypes.Edge {
	return s.queryEdges(s.stmtOutEdges, nodeID)
}

// GetInEdges queries all incoming edges of a node.
func (s *Store) getInEdges(nodeID string) []*basetypes.Edge {
	return s.queryEdges(s.stmtInEdges, nodeID)
}

// AllEdges queries every edge in the store (full table scan).
func (s *Store) allEdges() []*basetypes.Edge {
	return s.queryEdges(s.stmtAllEdges)
}

// GetRepoEdges queries all edges for a given repository in one JOIN by node repo prefix,
// replacing the per-node loop and substantially speeding up repo statistics.
func (s *Store) getRepoEdges(repoPrefix string) []*basetypes.Edge {
	if repoPrefix == "" {
		return nil
	}
	return s.queryEdges(s.stmtRepoEdges, repoPrefix)
}

// queryEdges is the generic edge-query wrapper: takes a prepared statement and args,
// scans rows, and assembles them into an edge slice.
func (s *Store) queryEdges(stmt *sql.Stmt, args ...any) []*basetypes.Edge {
	rows, err := stmt.Query(args...)
	if err != nil {
		panicOnFatal(err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil {
			panicOnFatal(err)
			return out
		}
		out = append(out, e)
	}
	return out
}

// -- counts and stats -----------------------------------------------------

// NodeCount returns the total number of nodes in the store.
func (s *Store) nodeCount() int {
	var n int
	if err := s.stmtNodeCount.QueryRow().Scan(&n); err != nil {
		panicOnFatal(err)
		return 0
	}
	return n
}

// EdgeCount returns the total number of edges in the store.
func (s *Store) edgeCount() int {
	var n int
	if err := s.stmtEdgeCount.QueryRow().Scan(&n); err != nil {
		panicOnFatal(err)
		return 0
	}
	return n
}

// Stats returns whole-store aggregate statistics: total nodes, total edges, distribution by kind,
// and distribution by language.
func (s *Store) stats() graph_store.GraphStats {
	st := graph_store.GraphStats{
		ByKind:     map[string]int{},
		ByLanguage: map[string]int{},
	}
	st.TotalNodes = s.nodeCount()
	st.TotalEdges = s.edgeCount()

	rows, err := s.stmtStatsByKind.Query()
	if err != nil {
		panicOnFatal(err)
		return st
	}
	for rows.Next() {
		var kind string
		var n int
		if err := rows.Scan(&kind, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return st
		}
		st.ByKind[kind] = n
	}
	_ = rows.Close()

	rows, err = s.stmtStatsByLanguage.Query()
	if err != nil {
		panicOnFatal(err)
		return st
	}
	for rows.Next() {
		var lang string
		var n int
		if err := rows.Scan(&lang, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return st
		}
		st.ByLanguage[lang] = n
	}
	_ = rows.Close()
	return st
}

// RepoStats returns per-repository breakdown statistics: total nodes, total edges, kind
// distribution, and language distribution for each repository.
func (s *Store) repoStats() map[string]graph_store.GraphStats {
	out := map[string]graph_store.GraphStats{}
	rows, err := s.stmtRepoStatsNodes.Query()
	if err != nil {
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo, kind, lang string
		var n int
		if err := rows.Scan(&repo, &kind, &lang, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return out
		}
		st, ok := out[repo]
		if !ok {
			st = graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
		}
		st.TotalNodes += n
		st.ByKind[kind] += n
		st.ByLanguage[lang] += n
		out[repo] = st
	}
	_ = rows.Close()

	rows, err = s.stmtRepoStatsEdges.Query()
	if err != nil {
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
			return out
		}
		st, ok := out[repo]
		if !ok {
			st = graph_store.GraphStats{ByKind: map[string]int{}, ByLanguage: map[string]int{}}
		}
		st.TotalEdges = n
		out[repo] = st
	}
	_ = rows.Close()
	return out
}

// RepoPrefixes queries the list of all existing repository prefixes, filtering out empty ones.
func (s *Store) repoPrefixes() []string {
	rows, err := s.stmtRepoPrefixes.Query()
	if err != nil {
		panicOnFatal(err)
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			panicOnFatal(err)
			return out
		}
		out = append(out, p)
	}
	return out
}

// -- provenance verification ---------------------------------------------

// EdgeIdentityRevisions returns the in-memory edge provenance change counter value.
func (s *Store) EdgeIdentityRevisions() int {
	return int(s.edgeIdentityRevs.Load())
}

// VerifyEdgeIdentities is a no-op for the SQL backend: each edge occupies exactly one row,
// which inherently satisfies the bidirectional adjacency-list pointer consistency constraint,
// so no validation traversal is needed.
func (s *Store) VerifyEdgeIdentities() error { return nil }

// -- memory estimation (advisory) ----------------------------------------

// perRowByteEstimate is a deliberately rough per-row byte cost --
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
		panicOnFatal(err)
		return est
	}
	if err := s.stmtRepoEdgeCount.QueryRow(repoPrefix).Scan(&e); err != nil {
		panicOnFatal(err)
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
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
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
		panicOnFatal(err)
		return out
	}
	for rows.Next() {
		var repo string
		var n int
		if err := rows.Scan(&repo, &n); err != nil {
			_ = rows.Close()
			panicOnFatal(err)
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

// -- helpers --------------------------------------------------------------

// panicOnFatal handles fatal storage errors uniformly: sql.ErrNoRows is ignored,
// all other unrecoverable database errors panic. The Store interface has no error
// return channel, so severe failures must not be silently swallowed.
func panicOnFatal(err error) {
	if err == nil {
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	panic(fmt.Errorf("graph_sqlite: %w", err))
}

// -- predicate-shaped reads ---------------------------------------------
//
// Each method runs one indexed SELECT and streams rows back via the
// iter.Seq[T] yield callback. Stops cleanly when yield returns false.
// Heavier than the equivalent bolt path (sql parsing + driver row
// materialisation) but cuts the resolver's wasted full-table scans
// down to "match-only" cardinality, which is the whole point.

// All three predicate iterators here MATERIALISE the query result
// into a slice before yielding, then iterate the slice. This avoids
// a deadlock peculiar to the SQLite backend's single-connection
// pool: a streaming rows-cursor holds THE connection, and any
// callback in the yield body that re-enters the store (e.g. GetNode
// to resolve an edge's caller) blocks forever waiting on the same
// connection. Materialise-then-yield releases the connection before
// the body runs, so re-entrant store calls work.
//
// The "predicate-shaped" win still holds: the indexed SELECT only
// fetches matching rows, not the whole table. We give up streaming
// memory savings (we still build a Go slice of *Edge / *Node) but
// keep the structural advantage that the row count flowing through
// scanEdge is proportional to the result, not the table.

// EdgesByKind iterates all edges of a given kind. It materialises the result slice
// before iterating so the database connection is released, preventing deadlocks from
// re-entrant queries inside the callback.
func (s *Store) edgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		out := s.queryEdgesSQL(`SELECT `+lookupEdgeCols+` FROM edges WHERE kind = ?`, string(kind))
		for _, e := range out {
			if !yield(e) {
				return
			}
		}
	}
}

// NodesByKind iterates nodes of a given kind, pre-loading the result slice to avoid
// connection deadlocks.
func (s *Store) nodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		out := s.queryNodesSQL(`SELECT `+lookupNodeCols+` FROM nodes WHERE kind = ?`, string(kind))
		for _, n := range out {
			if !yield(n) {
				return
			}
		}
	}
}

// EdgesWithUnresolvedTarget yields all edges whose target is an unresolved placeholder,
// supporting both unresolved-ID formats:
//  1. Pure placeholder `UNRS::X`: uses a half-open range scan on the to_id B-tree index to
//     directly locate the contiguous placeholder edge slice — very efficient.
//  2. Multi-repo composite `<repo>::UNRS::X`: uses LIKE matching; since the total count of
//     unresolved edges is small, the scan overhead is negligible.
//
// The query logic aligns exactly with the two formats recognised by graph.IsUnresolvedTarget.
func (s *Store) edgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		out := s.queryEdgesSQL(`SELECT ` + lookupEdgeCols + `
		FROM edges WHERE (to_id >= 'UNRS::' AND to_id < 'UNRS:;') OR to_id LIKE '%::UNRS::%'`)
		for _, e := range out {
			if !yield(e) {
				return
			}
		}
	}
}

// queryEdgesSQL executes a SQL query for edges, materialises the full result into a slice,
// closes the cursor, and returns — releasing the underlying database connection early so that
// nested store calls inside iteration callbacks cannot deadlock on a single connection.
// Complements the existing queryEdges helper (which takes a prepared statement); this method
// takes a raw SQL string, used by the various predicate iterators that pass inline queries.
func (s *Store) queryEdgesSQL(q string, args ...any) []*basetypes.Edge {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Edge
	for rows.Next() {
		e, err := scanEdge(rows)
		if err != nil || e == nil {
			continue
		}
		out = append(out, e)
	}
	return out
}

// queryNodesSQL is the queryEdgesSQL companion, specialised for raw SQL queries over nodes.
func (s *Store) queryNodesSQL(q string, args ...any) []*basetypes.Node {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	var out []*basetypes.Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil || n == nil {
			continue
		}
		out = append(out, n)
	}
	return out
}

// lookupChunkSize bounds the number of parameters per SQL IN query.
// Modern SQLite defaults SQLITE_MAX_VARIABLE_NUMBER to 32766; this constant is set well
// below that threshold to keep execution plans stable and avoid parse anomalies from very
// long parameter lists.
const lookupChunkSize = 5000

// GetNodesByIDs merges N single-ID point queries into ceil(N/lookupChunkSize) batched IN
// queries of the form `SELECT … FROM nodes WHERE id IN (?, ?, …)`. Large-scale resolution
// invokes this interface hundreds of thousands of times; chunked batch queries compress what
// would take hundreds of seconds down to single-digit seconds. Internally it dedupes the
// input IDs, filters out empty ones, executes chunked IN queries, and returns an ID→node map.
func (s *Store) getNodesByIDs(ids []string) map[string]*basetypes.Node {
	if len(ids) == 0 {
		return nil
	}
	// Dedupe + skip empty up front to keep the chunk loop honest.
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uniq = append(uniq, id)
	}
	out := make(map[string]*basetypes.Node, len(uniq))
	const nodeCols = lookupNodeCols
	for i := 0; i < len(uniq); i += lookupChunkSize {
		end := minInt(i+lookupChunkSize, len(uniq))
		chunk := uniq[i:end]
		placeholders := strings.Repeat(",?", len(chunk))[1:]
		q := `SELECT ` + nodeCols + ` FROM nodes WHERE id IN (` + placeholders + `)`
		args := make([]any, len(chunk))
		for j, id := range chunk {
			args[j] = id
		}
		for _, n := range s.queryNodesSQL(q, args...) {
			if n != nil {
				out[n.ID] = n
			}
		}
	}
	return out
}

// FindNodesByNames merges N single-name FindNodesByName calls into batched IN queries,
// grouping results by name in Go memory. The name column is indexed, so each query is an
// index seek; the returned map is structurally identical to assembling results by looping
// FindNodesByName manually.
func (s *Store) findNodesByNames(names []string) map[string][]*basetypes.Node {
	if len(names) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(names))
	uniq := make([]string, 0, len(names))
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		uniq = append(uniq, name)
	}
	out := make(map[string][]*basetypes.Node, len(uniq))
	const nodeCols = lookupNodeCols
	for i := 0; i < len(uniq); i += lookupChunkSize {
		end := minInt(i+lookupChunkSize, len(uniq))
		chunk := uniq[i:end]
		placeholders := strings.Repeat(",?", len(chunk))[1:]
		q := `SELECT ` + nodeCols + ` FROM nodes WHERE name IN (` + placeholders + `)`
		args := make([]any, len(chunk))
		for j, name := range chunk {
			args[j] = name
		}
		for _, n := range s.queryNodesSQL(q, args...) {
			if n == nil {
				continue
			}
			out[n.Name] = append(out[n.Name], n)
		}
	}
	return out
}

// BeginShadowLoad 准备 SQLite 接收 shadow graph；SQLite 无需额外预处理。
func (s *Store) BeginShadowLoadContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowTx != nil {
		return nil
	}
	s.shadowErr = nil
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = backendErr("shadow_begin", err)
		s.shadowErr = err
		return err
	}
	s.shadowTx = tx
	s.shadowInsertNode = tx.Stmt(s.stmtInsertNode)
	s.shadowInsertEdge = tx.Stmt(s.stmtInsertEdge)
	return nil
}

// BeginShadowLoadForRepo starts an atomic repository replacement. Existing
// generated rows remain visible to readers until FinishShadowLoad commits;
// AbortShadowLoad restores them unchanged.
func (s *Store) BeginShadowLoadForRepoContext(ctx context.Context, repoPrefix string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowTx != nil {
		return nil
	}
	s.shadowErr = nil
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		err = backendErr("shadow_repo_begin", err)
		s.shadowErr = err
		return err
	}
	s.shadowTx = tx
	s.shadowInsertNode = tx.Stmt(s.stmtInsertNode)
	s.shadowInsertEdge = tx.Stmt(s.stmtInsertEdge)
	if _, _, err := clearRepoDataTxContext(ctx, tx, repoPrefix); err != nil {
		err = backendErr("shadow_repo_clear", err)
		s.shadowErr = err
		return err
	}
	return nil
}

// FinishShadowLoad 完成 SQLite shadow graph 转存，返回提交错误。
func (s *Store) AddShadowBatchContext(ctx context.Context, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return fmt.Errorf("shadow load transaction is not open")
	}
	insertNode := s.shadowInsertNode
	insertEdge := s.shadowInsertEdge
	if insertNode == nil || insertEdge == nil {
		return fmt.Errorf("shadow load statements are not prepared")
	}
	for _, node := range nodes {
		if node == nil || node.ID == "" {
			continue
		}
		if err := s.insertNodeLocked(ctx, insertNode, node); err != nil {
			err = backendErr("shadow_add_node", err)
			s.shadowErr = err
			return err
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if err := s.insertEdgeLocked(ctx, insertEdge, edge); err != nil {
			err = backendErr("shadow_add_edge", err)
			s.shadowErr = err
			return err
		}
	}
	return nil
}

// AddShadowImportBindings stages generated import bindings in the active
// scoped shadow transaction. User-configured rows are never overwritten.
func (s *Store) AddShadowImportBindingsContext(ctx context.Context, bindings []graph_store.ImportBinding) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return fmt.Errorf("shadow load transaction is not open")
	}
	if err := insertImportBindings(s.shadowTx, bindings, true); err != nil {
		err = backendErr("shadow_add_import_bindings", err)
		s.shadowErr = err
		return err
	}
	return nil
}

// AddShadowMetadata stages file mtimes and repository freshness state in the
// active replacement transaction. Empty mtimes are authoritative for a full
// repository snapshot and therefore clear the previous ledger.
func (s *Store) AddShadowMetadataContext(ctx context.Context, mtimes map[string]int64, state graph_store.RepoIndexState) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowErr != nil {
		return s.shadowErr
	}
	if s.shadowTx == nil {
		return fmt.Errorf("shadow load transaction is not open")
	}
	if _, err := s.shadowTx.Exec(`DELETE FROM file_mtimes WHERE repo_prefix = ?`, state.RepoPrefix); err != nil {
		err = backendErr("shadow_metadata_delete_mtimes", err)
		s.shadowErr = err
		return err
	}
	if err := insertMtimesTx(s.shadowTx, state.RepoPrefix, mtimes); err != nil {
		err = backendErr("shadow_metadata_insert_mtimes", err)
		s.shadowErr = err
		return err
	}
	if err := setRepoIndexStateTx(s.shadowTx, state); err != nil {
		err = backendErr("shadow_metadata_set_state", err)
		s.shadowErr = err
		return err
	}
	return nil
}

// AbortShadowLoad rolls back a failed shadow transfer.
func (s *Store) AbortShadowLoadContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.closeShadowStatements()
	if s.shadowTx != nil {
		_ = s.shadowTx.Rollback()
	}
	s.shadowTx = nil
	s.shadowErr = nil
	return nil
}

// FinishShadowLoad commits all shadow batches as one SQLite transaction.
func (s *Store) FinishShadowLoadContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.shadowTx == nil {
		err := s.shadowErr
		s.shadowErr = nil
		return err
	}
	if s.shadowErr != nil {
		err := s.shadowErr
		_ = s.shadowTx.Rollback()
		s.closeShadowStatements()
		s.shadowTx = nil
		s.shadowErr = nil
		return err
	}
	err := s.shadowTx.Commit()
	s.closeShadowStatements()
	s.shadowTx = nil
	s.shadowErr = nil
	return backendErr("shadow_commit", err)
}

// closeShadowStatements releases transaction-bound prepared statements after a shadow load.
func (s *Store) closeShadowStatements() {
	if s.shadowInsertNode != nil {
		_ = s.shadowInsertNode.Close()
		s.shadowInsertNode = nil
	}
	if s.shadowInsertEdge != nil {
		_ = s.shadowInsertEdge.Close()
		s.shadowInsertEdge = nil
	}
}

// -- ShadowLoadCapable implementation ------------------------------------
// Compile-time static assertion: *Store implements graph_store.ShadowLoadCapable.
// Shadow-load batches keep the indexer's bounded memory policy while committing node and edge
// batches together. Resolver bulk-modification APIs remain independent of this transfer path.
var _ graph_store.ShadowLoadCapable = (*Store)(nil)
var _ graph_store.ScopedShadowLoadCapable = (*Store)(nil)
var _ graph_store.ScopedShadowBatchWriter = (*Store)(nil)
var _ graph_store.ScopedShadowMetadataWriter = (*Store)(nil)
var _ graph_store.ShadowBatchWriter = (*Store)(nil)
