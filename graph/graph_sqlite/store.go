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
	writeMu          writeGate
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
	// Maintenance purpose is immutable; privateNewStaging only qualifies deferred indexes.
	purpose          StorePurpose
	writableWAL      bool
	checkpointCancel context.CancelFunc
	checkpointDone   chan struct{}
	stopOnce         sync.Once
	closeGate        writeGate
	closed           bool
	sealed           bool
	closeErr         error
	// precompiled SQL prepared statements: compiled once at Open, released together at Close.
	stmtInsertNode         *sql.Stmt
	stmtGetNode            *sql.Stmt
	stmtGetNodePair        *sql.Stmt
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
var _ graph_store.ContextNodeValueFlowProjectionReader = (*Store)(nil)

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
	Purpose            StorePurpose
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
	if options.Purpose != StoreOnline && options.Purpose != StoreArtifact {
		return nil, errStorePurpose
	}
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
	options.Purpose = StoreArtifact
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
	if options.Purpose != StoreOnline && options.Purpose != StoreArtifact {
		return nil, errStorePurpose
	}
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
	// The retention limit applies after WAL reset; it is not a hard bound on an active WAL.
	autoCheckpoint := defaultAutoCheckpointPages
	dsn := fmt.Sprintf("%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(OFF)&_pragma=cache_size(-%d)&_pragma=temp_store(MEMORY)&_pragma=mmap_size(268435456)&_pragma=journal_size_limit(67108864)&_pragma=wal_autocheckpoint(%d)", path, pageCacheKiB, autoCheckpoint)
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
	s := &Store{db: db, dbPath: path, resolutionGate: make(chan struct{}, 1), purpose: options.Purpose, writableWAL: !readOnly && !strings.Contains(path, ":memory:")}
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
	if s.writableWAL && s.purpose == StoreOnline {
		maintenance, cancel := context.WithCancel(context.Background())
		s.checkpointCancel = cancel
		s.checkpointDone = make(chan struct{})
		go s.runCheckpointLoop(maintenance, walCheckpointInterval)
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

// prepare precompiles all node, edge, stats, and delete SQL prepared statements
// and stores them in the corresponding Store fields.
