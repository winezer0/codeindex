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
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.
type Store struct {
	snapshotNamespace string
	db                *sql.DB // native sqlite database handle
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
	shadowScoped     bool
	shadowUnscoped   bool
	shadowEndpoints  shadowEndpointCache
	// Private staging qualification is lifetime-local; deferred indexes are transaction-local.
	privateSchemaVersion      int
	shadowEdges               shadowEdgeMembership
	privateNewStaging         bool
	shadowEdgeIndexesDeferred bool
	edgeIdentityRevs          atomic.Int64 // monotonic edge-provenance change counter, in-memory atomic
	projectionRev             atomic.Uint64
	scopedMode                atomic.Bool
	unscopedMode              atomic.Bool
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
	stmtFileNodes          *sql.Stmt
	stmtAllNodes           *sql.Stmt
	stmtRepoStatsNodes     *sql.Stmt
	stmtRepoStatsEdges     *sql.Stmt
	stmtRepoNodeCount      *sql.Stmt
	stmtRepoEdgeCount      *sql.Stmt
	stmtAllRepoCountsNodes *sql.Stmt
	stmtAllRepoCountsEdges *sql.Stmt
	stmtInsertEdge         *sql.Stmt
	stmtOutEdges           *sql.Stmt
	stmtInEdges            *sql.Stmt
	stmtAllEdges           *sql.Stmt
	stmtEdgeCount          *sql.Stmt
	stmtRemoveEdge         *sql.Stmt
	stmtUpdateEdgeOrigin   *sql.Stmt
	stmtUpdateEdgeAttrs    *sql.Stmt
	stmtSelectEdgeOrigin   *sql.Stmt
	stmtDeleteEdgeByKey    *sql.Stmt
	stmtSelectFileNodeIDs  *sql.Stmt
}

// Compile-time static assertion: *Store fully implements graph_store.Store.
var _ graph_store.Store = (*Store)(nil)

// BackendName identifies the SQLite graph backend.
func (s *Store) BackendName() string { return "sqlite" }

// Open creates a new current-contract SQLite database or opens one with the exact current schema,
// and precompiles all hot-path prepared statements.
// WAL prewrite-log and synchronous=NORMAL are enabled by default, balancing write throughput
// with durability — the standard configuration for embedded SQLite under heavy write load.
// Passing ":memory:" opens an in-process temporary in-memory DB, suitable for unit tests
// that do not need on-disk persistence.
func Open(path string) (*Store, error) {
	return open(path, false, false, OpenOptions{})
}

// OpenOptions controls the read pool and per-connection page cache. Values of
// zero preserve the general-purpose defaults used by Open.
type OpenOptions struct {
	MaxOpenConnections int
	PageCacheBytes     int64
}

// OpenWithOptions opens a writable store with an explicit database resource budget.
func OpenWithOptions(path string, options OpenOptions) (*Store, error) {
	return open(path, false, false, options)
}

// OpenNewPrivateWithOptions exclusively creates an unpublished staging file.
// The caller owns the private path and publication; existing paths are rejected.
func OpenNewPrivateWithOptions(path string, options OpenOptions) (store *Store, err error) {
	if strings.TrimSpace(path) == "" || path == ":memory:" || strings.HasPrefix(path, "file:") || strings.Contains(path, "?") {
		return nil, errors.New(privateStagingPathError)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf(privateStagingCreateError, err)
	}
	// Only the newly reserved base file belongs to this constructor. Never
	// remove a sidecar which existed before the private SQLite open.
	defer func() {
		if err != nil {
			if cleanupErr := os.Remove(path); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf(privateStagingCleanupError, cleanupErr))
			}
		}
	}()
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf(privateStagingCloseError, err)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, statErr := os.Lstat(path + suffix); statErr == nil {
			return nil, fmt.Errorf(privateStagingSidecarError, path+suffix)
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return nil, fmt.Errorf(privateStagingInspectError, statErr)
		}
	}
	store, err = OpenWithOptions(path, options)
	if err != nil {
		return nil, err
	}
	if err = store.db.QueryRow(privateSchemaVersionSQL).Scan(&store.privateSchemaVersion); err != nil {
		err = errors.Join(err, store.Close())
		return nil, err
	}
	store.privateNewStaging = true
	return store, nil
}

// OpenValidated opens a writable store and verifies persisted scope identities
// and JSON-derived candidate indexes. It is not a semantic audit of every node
// and edge. Normal opens rely on the schema and transactional write contract.
func OpenValidated(path string) (*Store, error) {
	return open(path, false, true, OpenOptions{})
}

// OpenReadOnly opens an existing current-contract codeindex database without
// applying schema writes or creating a second database/sql connection in the caller. The read-only
// SQLite URI observes committed WAL frames without permitting database writes.
func OpenReadOnly(path string) (*Store, error) {
	return open(path, true, false, OpenOptions{})
}

// OpenReadOnlyValidated opens a read-only store and verifies persisted scope
// identities and JSON-derived candidate indexes before returning it.
func OpenReadOnlyValidated(path string) (*Store, error) {
	return open(path, true, true, OpenOptions{})
}
func open(path string, readOnly, validateIntegrity bool, options OpenOptions) (*Store, error) {
	maxOpenConnections, pageCacheBytes := normalizeOpenOptions(options)
	pageCacheKiB := pageCacheBytes / 1024
	if pageCacheKiB < 1 {
		pageCacheKiB = 1
	}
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
	dsn := fmt.Sprintf("%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(OFF)&_pragma=cache_size(-%d)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)&_pragma=journal_size_limit(67108864)", path, pageCacheKiB)
	if readOnly {
		dsn = fmt.Sprintf("file:%s?mode=ro&_pragma=cache_size(-%d)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)", path, pageCacheKiB)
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
		db.SetMaxOpenConns(maxOpenConnections)
	}
	freshDatabase := false
	if !readOnly {
		var tableName string
		err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='nodes'`).Scan(&tableName)
		if err == sql.ErrNoRows {
			freshDatabase = true
		} else if err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite schema probe: %w", err)
		}
		if !freshDatabase {
			if err := requireCodeindexSchema(db); err != nil {
				_ = db.Close()
				return nil, err
			}
		}
		if _, err := db.Exec(schemaSQL); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite schema: %w", err)
		}
		if err := ensureDatabaseMetadata(db, freshDatabase); err != nil {
			_ = db.Close()
			return nil, err
		}
		if err := ensureSearchIndex(db, freshDatabase); err != nil {
			_ = db.Close()
			return nil, err
		}
	} else if err := requireCodeindexSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, dbPath: path, resolutionGate: make(chan struct{}, 1)}
	s.snapshotNamespace = graph_store.NewSnapshotNamespace()
	var hasScopes, hasData bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM code_scopes LIMIT 1)`).Scan(&hasScopes); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite scope probe: %w", err)
	}
	if !hasScopes {
		if err := db.QueryRow(`SELECT
			EXISTS(SELECT 1 FROM nodes) OR EXISTS(SELECT 1 FROM edges) OR
			EXISTS(SELECT 1 FROM file_mtimes) OR
			EXISTS(SELECT 1 FROM constant_values) OR EXISTS(SELECT 1 FROM import_bindings) OR
			EXISTS(SELECT 1 FROM import_binding_unit_candidates)`).Scan(&hasData); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite graph mode probe: %w", err)
		}
	}
	s.scopedMode.Store(hasScopes)
	s.unscopedMode.Store(!hasScopes && hasData)
	s.resolutionGate <- struct{}{}
	if err := s.prepare(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite prepare: %w", err)
	}
	if validateIntegrity {
		if err := s.ValidateScopeIntegrityContext(context.Background()); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	if readOnly {
		if err := s.ValidateAnalysisContractContext(context.Background()); err != nil {
			_ = db.Close()
			return nil, err
		}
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

func normalizeOpenOptions(options OpenOptions) (int, int64) {
	maxOpenConnections := options.MaxOpenConnections
	if maxOpenConnections <= 0 {
		maxOpenConnections = runtime.NumCPU()
	}
	if maxOpenConnections > runtime.NumCPU() {
		maxOpenConnections = runtime.NumCPU()
	}
	if maxOpenConnections < 1 {
		maxOpenConnections = 1
	}
	pageCacheBytes := options.PageCacheBytes
	if pageCacheBytes <= 0 {
		pageCacheBytes = 32 << 20
	}
	return maxOpenConnections, pageCacheBytes
}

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
// New private loads abort unfinished shadow work before the WAL loop is stopped.
// It then runs one final truncating checkpoint so the
// graceful shutdown reclaims WAL disk space and leaves no inflated log file behind.
func (s *Store) Close() error {
	abortErr := s.abortPrivateShadowForClose()
	s.stopCheckpointLoop()
	if s.checkpointDone != nil { // on-disk store: drain the WAL one last time
		_ = s.CheckpointWAL()
	}
	stmts := []*sql.Stmt{
		s.stmtInsertNode, s.stmtGetNode, s.stmtGetNodeByQual,
		s.stmtFindByName, s.stmtFileNodes,
		s.stmtAllNodes,
		s.stmtRepoStatsNodes, s.stmtRepoStatsEdges,
		s.stmtRepoNodeCount, s.stmtRepoEdgeCount,
		s.stmtAllRepoCountsNodes, s.stmtAllRepoCountsEdges,
		s.stmtInsertEdge, s.stmtOutEdges, s.stmtInEdges,
		s.stmtAllEdges, s.stmtEdgeCount, s.stmtRemoveEdge,
		s.stmtUpdateEdgeOrigin, s.stmtUpdateEdgeAttrs, s.stmtSelectEdgeOrigin, s.stmtDeleteEdgeByKey,
		s.stmtSelectFileNodeIDs,
	}
	for _, st := range stmts {
		if st != nil {
			_ = st.Close()
		}
	}
	closeErr := s.db.Close()
	if abortErr != nil {
		return errors.Join(abortErr, closeErr)
	}
	return closeErr
}

// prepare precompiles all node, edge, stats, and delete SQL prepared statements
// and stores them in the corresponding Store fields.
