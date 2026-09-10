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
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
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
	projectionRev    atomic.Uint64
	scopedMode       atomic.Bool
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
	stmtSelectRepoNodeIDs  *sql.Stmt
	stmtDeleteNodeByFile   *sql.Stmt
	stmtDeleteNodeByRepo   *sql.Stmt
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
	return open(path, false)
}

// OpenReadOnly opens an existing current-contract codeindex database without
// applying schema writes or creating a second database/sql connection in the caller. The immutable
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
	var hasScopes, hasUnscopedNodes bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM code_scopes LIMIT 1)`).Scan(&hasScopes); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite scope probe: %w", err)
	}
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM nodes WHERE scope_id = '' OR scope_id IS NULL)`).Scan(&hasUnscopedNodes); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite node scope probe: %w", err)
	}
	if hasScopes && hasUnscopedNodes {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite graph contains unscoped nodes in a scoped database")
	}
	s.scopedMode.Store(hasScopes)
	s.resolutionGate <- struct{}{}
	if err := s.prepare(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite prepare: %w", err)
	}
	if err := s.ValidateScopeIntegrityContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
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
func requireCodeindexSchema(db *sql.DB) error {
	for _, table := range []string{
		"nodes", "edges", "code_scopes", "file_mtimes", "repo_index_state",
		"constant_values", "import_bindings", "ref_facts", "edge_candidate_targets",
		"node_search_fts", "codeindex_meta",
	} {
		var name string
		err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=? LIMIT 1", table).Scan(&name)
		if err != nil || name != table {
			return fmt.Errorf("sqlite schema: required table %s not found; rebuild required", table)
		}
	}
	for table, contract := range map[string][]string{
		"nodes":                  {"id", "scope_id", "workspace_id", "repo_prefix", "project_id", "file_path", "access_boundaries_json", "access_boundary_state"},
		"edges":                  {"from_id", "to_id", "kind", "file_path"},
		"code_scopes":            {"scope_id", "workspace_id", "repo_prefix", "project_id"},
		"codeindex_meta":         {"id", "schema_version", "identity_version", "search_index_version"},
		"edge_candidate_targets": {"edge_id", "target_id", "candidate_ordinal"},
		"file_mtimes":            {"scope_id", "repo_prefix", "file_path", "mtime_ns"},
		"repo_index_state":       {"scope_id", "workspace_id", "repo_prefix", "project_id", "indexed_sha", "analysis_contract_snapshot"},
		"constant_values":        {"scope_id", "node_id", "workspace_id", "repo_prefix", "file_path", "value"},
		"import_bindings":        {"workspace_id", "scope_id", "repo_prefix", "project_id", "file_path", "start_line", "start_col", "binding_ordinal"},
		"ref_facts":              {"workspace_id", "scope_id", "repo_prefix", "from_id", "to_id", "kind", "line", "file_path"},
	} {
		if err := requireTableColumns(db, table, contract); err != nil {
			return err
		}
	}
	for table, primaryKey := range map[string][]string{
		"codeindex_meta":         {"id"},
		"nodes":                  {"id"},
		"code_scopes":            {"scope_id"},
		"file_mtimes":            {"scope_id", "file_path"},
		"repo_index_state":       {"scope_id"},
		"constant_values":        {"scope_id", "node_id"},
		"import_bindings":        {"scope_id", "project_id", "file_path", "start_line", "start_col", "binding_ordinal"},
		"ref_facts":              {"scope_id", "from_id", "to_id", "kind", "line"},
		"edge_candidate_targets": {"edge_id", "target_id"},
	} {
		if err := requireTablePrimaryKey(db, table, primaryKey); err != nil {
			return err
		}
	}
	return ensureDatabaseMetadata(db, false)
}
func requireTableColumns(db *sql.DB, table string, required []string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("sqlite schema: inspect %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	columns := make(map[string]struct{}, len(required))
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return fmt.Errorf("sqlite schema: inspect %s: %w", table, err)
		}
		columns[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite schema: inspect %s: %w", table, err)
	}
	for _, column := range required {
		if _, ok := columns[column]; !ok {
			return fmt.Errorf("sqlite schema: table %s is missing column %s; rebuild required", table, column)
		}
	}
	return nil
}
func requireTablePrimaryKey(db *sql.DB, table string, required []string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return fmt.Errorf("sqlite schema: inspect primary key %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	primaryKey := make(map[int]string, len(required))
	for rows.Next() {
		var cid, notNull, keyOrdinal int
		var name, columnType string
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &keyOrdinal); err != nil {
			return fmt.Errorf("sqlite schema: inspect primary key %s: %w", table, err)
		}
		if keyOrdinal > 0 {
			primaryKey[keyOrdinal] = name
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("sqlite schema: inspect primary key %s: %w", table, err)
	}
	if len(primaryKey) != len(required) {
		return fmt.Errorf("sqlite schema: table %s has an incompatible primary key; rebuild required", table)
	}
	for ordinal, column := range required {
		if primaryKey[ordinal+1] != column {
			return fmt.Errorf("sqlite schema: table %s has an incompatible primary key; rebuild required", table)
		}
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
		s.stmtFindByName, s.stmtFileNodes,
		s.stmtAllNodes,
		s.stmtRepoStatsNodes, s.stmtRepoStatsEdges,
		s.stmtRepoNodeCount, s.stmtRepoEdgeCount,
		s.stmtAllRepoCountsNodes, s.stmtAllRepoCountsEdges,
		s.stmtInsertEdge, s.stmtOutEdges, s.stmtInEdges,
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
		`INSERT OR REPLACE INTO nodes (`+nodeCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	prep(&s.stmtGetNode,
		`SELECT `+nodeCols+` FROM nodes WHERE id = ?`)
	prep(&s.stmtGetNodeByQual,
		`SELECT `+nodeCols+` FROM nodes WHERE qual_name = ? LIMIT 1`)
	prep(&s.stmtFindByName,
		`SELECT `+nodeCols+` FROM nodes WHERE name = ?`)
	prep(&s.stmtFileNodes,
		`SELECT `+nodeCols+` FROM nodes WHERE file_path = ?`)
	prep(&s.stmtAllNodes,
		`SELECT `+nodeCols+` FROM nodes`)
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
	const edgeCols = lookupEdgeCols
	const edgeInsertCols = lookupEdgeCols + `, relation_identity`
	edgeInsertSQL := fmt.Sprintf(
		`INSERT INTO edges (%s) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(from_id, to_id, kind, file_path, line, source_col, arg_count, alias, relation_identity) DO UPDATE SET
			 target_module_class = excluded.target_module_class,
			 resolution_state = excluded.resolution_state,
			 target_relation = excluded.target_relation,
			 resolution_evidence = excluded.resolution_evidence,
			 boundary_kind = excluded.boundary_kind,
			 origin = excluded.origin,
			 cross_repo = excluded.cross_repo,
			 vias = excluded.vias,
			 meta = excluded.meta
		 RETURNING vias`,
		edgeInsertCols,
	)
	prep(&s.stmtInsertEdge, edgeInsertSQL)
	prep(&s.stmtOutEdges,
		`SELECT `+edgeCols+` FROM edges WHERE from_id = ?`)
	prep(&s.stmtInEdges,
		`SELECT `+edgeCols+` FROM edges WHERE to_id = ?`)
	prep(&s.stmtAllEdges,
		`SELECT `+edgeCols+` FROM edges`)
	prep(&s.stmtEdgeCount,
		`SELECT COUNT(*) FROM edges`)
	prep(&s.stmtRemoveEdge,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ?`)
	prep(&s.stmtSelectEdgeOrigin,
		`SELECT origin FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`)
	prep(&s.stmtUpdateEdgeOrigin,
		`UPDATE edges SET origin = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`)
	prep(&s.stmtUpdateEdgeAttrs,
		`UPDATE edges SET target_module_class = ?, resolution_state = ?, target_relation = ?, resolution_evidence = ?, boundary_kind = ?, origin = ?, cross_repo = ?, vias = ?, meta = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`)
	prep(&s.stmtDeleteEdgeByKey,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`)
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
// metaWire typed DTO).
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
		argCount      sql.NullString
		boundaryBlob  []byte
		boundaryState sql.NullString
	)
	err := scanner.Scan(
		&n.ID, &n.Kind, &n.Name, &n.QualName, &n.FilePath,
		&n.StartLine, &n.StartCol, &n.EndLine, &n.EndCol, &n.Language,
		&n.ModuleClass, &n.ResolutionState, &n.DeclarationOrigin, &n.BoundaryKind,
		&n.RepoPrefix, &n.PkgName, &n.UnitID, &n.UnitKind, &n.WorkspaceID, &n.ProjectID, &n.ScopeID, &n.TypeName, &n.Ecosys, &argCount,
		&sig, &vis, &doc, &metaBlob, &boundaryBlob, &boundaryState,
	)
	if err != nil {
		return nil, err
	}
	if argCount.Valid && argCount.String != "" {
		value, parseErr := basetypes.ParseArityRange(argCount.String)
		if parseErr != nil {
			return nil, parseErr
		}
		n.ArgCount = &value
	}
	if len(metaBlob) > 0 {
		m, derr := decodeMeta(metaBlob)
		if derr != nil {
			return nil, derr
		}
		n.Meta = m
	}
	if len(boundaryBlob) > 0 {
		boundaries, derr := decodeAccessBoundaries(boundaryBlob)
		if derr != nil {
			return nil, derr
		}
		n.AccessBoundaries = boundaries
	} else {
		n.AccessBoundaries = []basetypes.AccessBoundaryFact{}
	}
	if boundaryState.Valid {
		n.AccessBoundaryState = basetypes.AccessBoundaryState(boundaryState.String)
	} else {
		n.AccessBoundaryState = basetypes.AccessBoundaryStateUnknown
	}
	if n.AccessBoundaryState == "" {
		n.AccessBoundaryState = basetypes.AccessBoundaryStateUnknown
	}
	if n.AccessBoundaryState == basetypes.AccessBoundaryStateUnknown || n.AccessBoundaryState == basetypes.AccessBoundaryStateParsed {
		return nil, fmt.Errorf("sqlite node access boundaries: state %q is not persistable", n.AccessBoundaryState)
	}
	if err := callable.NormalizeAccessBoundaries(&n); err != nil {
		return nil, fmt.Errorf("sqlite node access boundaries: %w", err)
	}
	if err := callable.ValidateIndexedAccessBoundaries(&n); err != nil {
		return nil, fmt.Errorf("sqlite node access boundaries: %w", err)
	}
	// Restore the promoted columns into Meta. They are authoritative for
	// rows written after the promotion; a NULL column
	// is left alone so the blob-carried value survives.
	restorePromotedMeta(&n, sig, vis, doc)
	// Version is part of canonical module identity. Older SQLite schemas do not
	// have a dedicated column, so restore it from metadata and then from the ID.
	if n.Version == "" && n.Meta != nil {
		if version, ok := n.Meta[basetypes.MetaVersion].(string); ok {
			n.Version = version
		}
	}
	if n.Version == "" {
		n.Version = basetypes.ToNodeFromID(n.ID).Version
	}
	if n.SystemLayer == basetypes.SystemLayerNone {
		n.SystemLayer = basetypes.ToNodeFromID(n.ID).SystemLayer
	}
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
		viasBlob  string
		argCount  sql.NullString
	)
	err := scanner.Scan(
		&e.From, &e.To, &e.Kind,
		&e.TargetModuleClass, &e.ResolutionState, &e.TargetRelation, &e.ResolutionEvidence, &e.BoundaryKind,
		&e.SourceFile, &e.Line, &e.SourceCol,
		&e.Origin,
		&crossRepo, &viasBlob, &e.Alias, &argCount, &metaBlob,
	)
	if err != nil {
		return nil, err
	}
	e.CrossRepo = crossRepo != 0
	e.Vias, err = decodeVias(viasBlob)
	if err != nil {
		return nil, err
	}
	if argCount.Valid && argCount.String != "" {
		value, parseErr := basetypes.ParseArityRange(argCount.String)
		if parseErr != nil {
			return nil, parseErr
		}
		e.ArgCount = &value
	}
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
	if err := graph_store.NormalizePersistedAccessBoundaries(n); err != nil {
		return err
	}
	sig, vis, doc, blobMeta := extractPromotedMeta(n.Meta)
	metaBlob, err := encodeMeta(blobMeta)
	if err != nil {
		return err
	}
	var argCount any
	if n.ArgCount != nil {
		argCount = n.ArgCount.String()
	}
	boundaryBlob, err := encodeAccessBoundaries(n.AccessBoundaries)
	if err != nil {
		return err
	}
	_, err = stmt.ExecContext(ctx,
		n.ID, string(n.Kind), n.Name, n.QualName, n.FilePath,
		n.StartLine, n.StartCol, n.EndLine, n.EndCol, n.Language,
		n.ModuleClass, n.ResolutionState, n.DeclarationOrigin, n.BoundaryKind,
		n.RepoPrefix, n.PkgName, n.UnitID, n.UnitKind, n.WorkspaceID, n.ProjectID, n.ScopeID, n.TypeName, n.Ecosys, argCount,
		sig, vis, doc, metaBlob, boundaryBlob, string(n.AccessBoundaryState),
	)
	return err
}

// AddEdge inserts a single edge, idempotent on the logical key (from,to,kind,file_path,line) —
// repeated calls do not create duplicate rows. Transient edges to proxy nodes are skipped;
// duplicate Vias are resolved by the same deterministic policy used by the in-memory graph.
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
	if err := s.insertEdgeLocked(ctx, s.stmtInsertEdge, s.db, e); err != nil {
		return err
	}
	return contextErr(ctx)
}

type edgeQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// insertEdgeLocked is the low-level edge-insert logic. It merges the incoming
// Vias with the row already stored under the write transaction before encoding
// the canonical sorted JSON array.
func (s *Store) insertEdgeLocked(ctx context.Context, stmt *sql.Stmt, queryer edgeQueryer, e *basetypes.Edge) error {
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
	var argCount any
	if e.ArgCount != nil {
		argCount = e.ArgCount.String()
	} else {
		argCount = ""
	}
	var storedVias string
	key := basetypes.EdgeKeyOf(e)
	err = queryer.QueryRowContext(ctx,
		`SELECT vias FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity,
	).Scan(&storedVias)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	} else if err != nil {
		return err
	}
	if storedVias != "" {
		oldVias, decodeErr := decodeVias(storedVias)
		if decodeErr != nil {
			return decodeErr
		}
		e.Vias = basetypes.MergeVias(oldVias, e.Vias)
	} else {
		e.Vias = basetypes.NormalizeVias(e.Vias)
	}
	viasBlob, err := encodeVias(e.Vias)
	if err != nil {
		return err
	}
	err = stmt.QueryRowContext(ctx,
		e.From, e.To, string(e.Kind),
		e.TargetModuleClass, e.ResolutionState, e.TargetRelation, e.ResolutionEvidence, e.BoundaryKind,
		e.SourceFile, e.Line, e.SourceCol,
		e.Origin,
		crossRepo, viasBlob, e.Alias, argCount, metaBlob, key.RelationIdentity,
	).Scan(&storedVias)
	if err == nil {
		e.Vias, err = decodeVias(storedVias)
	}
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
		if err := s.insertEdgeLocked(ctx, insertEdge, tx, e); err != nil {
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
	key := basetypes.EdgeKeyOf(e)
	row := s.stmtSelectEdgeOrigin.QueryRowContext(ctx, e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
	if err := row.Scan(&storedOrigin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if storedOrigin == newOrigin {
		return false, nil
	}
	if _, err := s.stmtUpdateEdgeOrigin.ExecContext(ctx, newOrigin, e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity); err != nil {
		return false, err
	}
	// Reflect the change on the caller's struct, mirroring the
	// in-memory store which mutates the in-graph *Edge in place.
	e.Origin = newOrigin
	s.edgeIdentityRevs.Add(1)
	return true, contextErr(ctx)
}

// PersistEdgeAttributes persists all stored non-key edge attributes. It updates the full row
// matched by the edge's complete logical key and ignores missing rows.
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
	var storedVias string
	key := basetypes.EdgeKeyOf(e)
	if err := s.db.QueryRowContext(ctx,
		`SELECT vias FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity,
	).Scan(&storedVias); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	stored, err := decodeVias(storedVias)
	if err != nil {
		return err
	}
	e.Vias = basetypes.MergeVias(stored, e.Vias)
	viasBlob, err := encodeVias(e.Vias)
	if err != nil {
		return err
	}
	var crossRepo int64
	if e.CrossRepo {
		crossRepo = 1
	}
	if _, err := s.stmtUpdateEdgeAttrs.ExecContext(ctx,
		e.TargetModuleClass, e.ResolutionState, e.TargetRelation, e.ResolutionEvidence, e.BoundaryKind,
		e.Origin, crossRepo, viasBlob, metaBlob,
		e.From, e.To, string(e.Kind), e.SourceFile, e.Line, e.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity,
	); err != nil {
		return err
	}
	return contextErr(ctx)
}
func (s *Store) reindexEdgeByKeyContext(ctx context.Context, oldKey basetypes.EdgeKey, e *basetypes.Edge) error {
	if e == nil || oldKey == basetypes.EdgeKeyOf(e) {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, err := s.stmtDeleteEdgeByKey.ExecContext(ctx, oldKey.From, oldKey.To, string(oldKey.Kind), oldKey.FilePath, oldKey.Line, oldKey.SourceCol, oldKey.ArgCount, oldKey.Alias, oldKey.RelationIdentity); err != nil {
		return err
	}
	if err := s.insertEdgeLocked(ctx, s.stmtInsertEdge, s.db, e); err != nil {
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

// ReindexEdges rebuilds multiple edges in one transaction.
func (s *Store) reindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if len(batch) == 0 {
		return contextErr(ctx)
	}
	if err := contextErr(ctx); err != nil {
		restoreEdgeIdentities(batch)
		return err
	}
	for _, r := range batch {
		if r.Edge != nil && r.OldKey == nil {
			restoreEdgeIdentities(batch)
			return fmt.Errorf("edge reindex for %q is missing old key", r.Edge.From)
		}
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		restoreEdgeIdentities(batch)
		return err
	}
	defer tx.Rollback()
	delStmt := tx.Stmt(s.stmtDeleteEdgeByKey)
	insStmt := tx.Stmt(s.stmtInsertEdge)
	for _, r := range batch {
		if r.Edge == nil || r.OldKey == nil {
			continue
		}
		oldKey := *r.OldKey
		if oldKey == basetypes.EdgeKeyOf(r.Edge) {
			continue
		}
		if _, err := delStmt.ExecContext(ctx, oldKey.From, oldKey.To, string(oldKey.Kind), oldKey.FilePath, oldKey.Line, oldKey.SourceCol, oldKey.ArgCount, oldKey.Alias, oldKey.RelationIdentity); err != nil {
			restoreEdgeIdentities(batch)
			return err
		}
	}
	for _, r := range batch {
		if r.Edge == nil || r.OldKey == nil {
			continue
		}
		oldKey := *r.OldKey
		if oldKey == basetypes.EdgeKeyOf(r.Edge) {
			continue
		}
		if err := s.insertEdgeLocked(ctx, insStmt, tx, r.Edge); err != nil {
			restoreEdgeIdentities(batch)
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		restoreEdgeIdentities(batch)
		return err
	}
	return nil
}
func restoreEdgeIdentities(batch []graph_store.EdgeReindex) {
	for _, r := range batch {
		if r.Edge == nil || r.OldKey == nil {
			continue
		}
		old := *r.OldKey
		r.Edge.From = old.From
		r.Edge.To = old.To
		r.Edge.Kind = old.Kind
		r.Edge.SourceFile = old.FilePath
		r.Edge.Line = old.Line
		r.Edge.SourceCol = old.SourceCol
	}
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
			key := basetypes.EdgeKeyOf(u.Edge)
			row := selStmt.QueryRowContext(ctx, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line, u.Edge.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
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
			if _, err := updStmt.ExecContext(ctx, u.NewOrigin, u.Edge.From, u.Edge.To, string(u.Edge.Kind), u.Edge.SourceFile, u.Edge.Line, u.Edge.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity); err != nil {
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
func (s *Store) removeEdgesByKeyContext(ctx context.Context, keys []basetypes.EdgeKey) (int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	seen := make(map[basetypes.EdgeKey]struct{}, len(keys))
	removed := 0
	for _, key := range keys {
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`, key.From, key.To, string(key.Kind), key.FilePath, key.Line, key.SourceCol, key.ArgCount, key.Alias, key.RelationIdentity)
		if err != nil {
			return 0, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		removed += int(count)
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return removed, contextErr(ctx)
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
func (s *Store) evictRepoContext(ctx context.Context, repository scope.RepositoryScope) (nodesRemoved, edgesRemoved int, err error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	nodesRemoved, edgesRemoved, err = clearRepoDataTxContext(ctx, tx, repository)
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
func clearRepoDataTxContext(ctx context.Context, tx *sql.Tx, repository scope.RepositoryScope) (nodesRemoved, edgesRemoved int, err error) {
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE workspace_id = ? AND repo_prefix = ?`, repository.WorkspaceID, repository.RepoPrefix).Scan(&nodesRemoved); err != nil {
		return 0, 0, err
	}
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?) OR to_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?)`, repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix).Scan(&edgesRemoved); err != nil {
		return 0, 0, err
	}
	scopeIDs, err := scopeIDsForRepoTxContext(ctx, tx, repository)
	if err != nil {
		return 0, 0, err
	}
	if err := deleteScopeRowsTxContext(ctx, tx, "import_bindings", scopeIDs, "resolution_source <> ?", basetypes.ImportBindingSourceUserConfig); err != nil {
		return 0, 0, err
	}
	for _, table := range []string{"file_mtimes", "constant_values", "ref_facts", "repo_index_state"} {
		if err := deleteScopeRowsTxContext(ctx, tx, table, scopeIDs, ""); err != nil {
			return 0, 0, err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM edges WHERE from_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?) OR to_id IN (SELECT id FROM nodes WHERE workspace_id = ? AND repo_prefix = ?)`, repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix); err != nil {
		return 0, 0, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM nodes WHERE workspace_id = ? AND repo_prefix = ?`, repository.WorkspaceID, repository.RepoPrefix); err != nil {
		return 0, 0, err
	}
	if err := deleteCodeScopesTxContext(ctx, tx, scopeIDs); err != nil {
		return 0, 0, err
	}
	return nodesRemoved, edgesRemoved, nil
}
func deleteCodeScopesTxContext(ctx context.Context, tx *sql.Tx, scopeIDs []string) error {
	if len(scopeIDs) == 0 {
		return nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(scopeIDs)), ",")
	args := make([]any, 0, len(scopeIDs)+1)
	for _, id := range scopeIDs {
		args = append(args, id)
	}
	args = append(args, basetypes.ImportBindingSourceUserConfig)
	_, err := tx.ExecContext(ctx, `DELETE FROM code_scopes WHERE scope_id IN (`+placeholders+`) AND NOT EXISTS (SELECT 1 FROM import_bindings WHERE import_bindings.scope_id = code_scopes.scope_id AND import_bindings.resolution_source = ?)`, args...)
	return err
}
func scopeIDsForRepoTxContext(ctx context.Context, tx *sql.Tx, repository scope.RepositoryScope) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT scope_id FROM code_scopes WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT DISTINCT scope_id FROM nodes WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM repo_index_state WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM constant_values WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM import_bindings WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''
UNION SELECT scope_id FROM ref_facts WHERE workspace_id = ? AND repo_prefix = ? AND scope_id <> ''`,
		repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix,
		repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix,
		repository.WorkspaceID, repository.RepoPrefix, repository.WorkspaceID, repository.RepoPrefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
func deleteScopeRowsTxContext(ctx context.Context, tx *sql.Tx, table string, scopeIDs []string, suffix string, suffixArgs ...any) error {
	if len(scopeIDs) == 0 {
		return nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(scopeIDs)), ",")
	query := `DELETE FROM ` + table + ` WHERE scope_id IN (` + placeholders + `)`
	args := make([]any, 0, len(scopeIDs)+len(suffixArgs))
	for _, id := range scopeIDs {
		args = append(args, id)
	}
	if suffix != "" {
		query += " AND " + suffix
		args = append(args, suffixArgs...)
	}
	_, err := tx.ExecContext(ctx, query, args...)
	return err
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
	for _, id := range ids {
		for _, table := range []string{"constant_values"} {
			if _, err := s.db.ExecContext(ctx, `DELETE FROM `+table+` WHERE node_id = ?`, id); err != nil {
				return 0, edgesRemoved, err
			}
		}
		if _, err := s.db.ExecContext(ctx, `DELETE FROM ref_facts WHERE from_id = ? OR to_id = ?`, id, id); err != nil {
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
// long parameter lists.
const lookupChunkSize = 5000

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
func (s *Store) BeginShadowLoadForRepoContext(ctx context.Context, repository scope.RepositoryScope) error {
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
	if err := scope.ValidateRepositoryScope(repository); err != nil {
		s.shadowErr = err
		return err
	}
	if _, _, err := clearRepoDataTxContext(ctx, tx, repository); err != nil {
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
	if err := s.validateNodesForWrite(nodes); err != nil {
		s.shadowErr = err
		return err
	}
	for _, node := range nodes {
		if node != nil && node.ScopeID != "" {
			if err := registerScopeContextWithExecutor(ctx, s.shadowTx, scope.CodeScope{
				ScopeID: node.ScopeID, WorkspaceID: node.WorkspaceID,
				RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID,
			}); err != nil {
				s.shadowErr = backendErr("shadow_register_node_scope", err)
				return s.shadowErr
			}
		}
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
		if err := s.insertEdgeLocked(ctx, insertEdge, s.shadowTx, edge); err != nil {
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
	if err := registerImportBindingScopesTxContext(ctx, s.shadowTx, bindings); err != nil {
		err = backendErr("shadow_register_import_scopes", err)
		s.shadowErr = err
		return err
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
	if state.ScopeID == "" {
		err := fmt.Errorf("shadow metadata: scope ID is required")
		s.shadowErr = err
		return err
	}
	codeScope := scope.CodeScope{WorkspaceID: state.WorkspaceID, RepoPrefix: state.RepoPrefix, ProjectID: state.ProjectID, ScopeID: state.ScopeID}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		s.shadowErr = err
		return err
	}
	if _, err := s.shadowTx.Exec(`INSERT INTO code_scopes(scope_id, workspace_id, repo_prefix, project_id) VALUES (?, ?, ?, ?) ON CONFLICT(scope_id) DO UPDATE SET repo_prefix=excluded.repo_prefix`, codeScope.ScopeID, codeScope.WorkspaceID, codeScope.RepoPrefix, codeScope.ProjectID); err != nil {
		err = backendErr("shadow_metadata_register_scope", err)
		s.shadowErr = err
		return err
	}
	if _, err := s.shadowTx.Exec(`DELETE FROM file_mtimes WHERE scope_id = ?`, state.ScopeID); err != nil {
		err = backendErr("shadow_metadata_delete_mtimes", err)
		s.shadowErr = err
		return err
	}
	if err := insertMtimesTx(s.shadowTx, codeScope, mtimes); err != nil {
		err = backendErr("shadow_metadata_insert_mtimes", err)
		s.shadowErr = err
		return err
	}
	var nodeCount, edgeCount int
	if state.RepoPrefix == "" {
		if err := s.shadowTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes`).Scan(&nodeCount); err != nil {
			err = backendErr("shadow_metadata_count_nodes", err)
			s.shadowErr = err
			return err
		}
		if err := s.shadowTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges`).Scan(&edgeCount); err != nil {
			err = backendErr("shadow_metadata_count_edges", err)
			s.shadowErr = err
			return err
		}
	} else {
		if err := s.shadowTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE workspace_id = ? AND repo_prefix = ?`, state.WorkspaceID, state.RepoPrefix).Scan(&nodeCount); err != nil {
			err = backendErr("shadow_metadata_count_repo_nodes", err)
			s.shadowErr = err
			return err
		}
		if err := s.shadowTx.QueryRowContext(ctx, `SELECT COUNT(*) FROM edges e JOIN nodes n ON n.id = e.from_id WHERE n.workspace_id = ? AND n.repo_prefix = ?`, state.WorkspaceID, state.RepoPrefix).Scan(&edgeCount); err != nil {
			err = backendErr("shadow_metadata_count_repo_edges", err)
			s.shadowErr = err
			return err
		}
	}
	state.NodeCount = nodeCount
	state.EdgeCount = edgeCount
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
