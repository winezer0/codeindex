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
	"database/sql"
	"fmt"
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
	_ "modernc.org/sqlite"
)

// Store is the SQLite-backed persistent graph store implementation, fully implementing graph_store.Store.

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
	prep(&s.stmtInsertNode, nodeUpsertSQL())
	prep(&s.stmtGetNode,
		`SELECT `+nodeCols+` FROM nodes WHERE id = ?`)
	prep(&s.stmtGetNodePair,
		`SELECT `+nodeCols+` FROM nodes WHERE id IN (?, ?)`)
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
		`INSERT INTO edges (%s) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			 ON CONFLICT(from_id, to_id, kind, file_path, line, source_col, arg_count, alias, relation_identity) DO UPDATE SET
			 target_module_class = excluded.target_module_class,
			 resolution_state = excluded.resolution_state,
			 target_relation = excluded.target_relation,
			 resolution_evidence = excluded.resolution_evidence,
			 call_boundary_kind = excluded.call_boundary_kind,
			 origin = excluded.origin,
			 cross_repo = excluded.cross_repo,
			 vias = excluded.vias,
			 meta = excluded.meta,
			 unresolved_target = excluded.unresolved_target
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
		`UPDATE edges SET target_module_class = ?, resolution_state = ?, target_relation = ?, resolution_evidence = ?, call_boundary_kind = ?, origin = ?, cross_repo = ?, vias = ?, meta = ?, unresolved_target = ? WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`)
	prep(&s.stmtDeleteEdgeByKey,
		`DELETE FROM edges WHERE from_id = ? AND to_id = ? AND kind = ? AND file_path = ? AND line = ? AND source_col = ? AND arg_count = ? AND alias = ? AND relation_identity = ?`)
	prep(&s.stmtSelectFileNodeIDs,
		`SELECT id FROM nodes WHERE file_path = ?`)

	return err
}

// nodeUpsertSQL replaces every mutable column without deleting the existing row.
func nodeUpsertSQL() string {
	columns := strings.Split(storedNodeCols, ", ")
	updates := make([]string, 0, len(columns)-1)
	for _, column := range columns[1:] {
		updates = append(updates, column+"=excluded."+column)
	}
	// The final binding enables structural equality for a native scoped ID.
	// These are the persisted identity fields projected by Node.IdentityTarget.
	identityColumns := []string{"kind", "name", "qual_name", "file_path", "start_line", "start_col",
		"language", "pkg_name", "scope_id", "type_name", "ecosys", "version", "system_layer", "arg_count"}
	identityMatches := make([]string, 0, len(identityColumns))
	for _, column := range identityColumns {
		identityMatches = append(identityMatches, "nodes."+column+" IS excluded."+column)
	}
	return `INSERT INTO nodes (` + storedNodeCols + `) VALUES (` + inPlaceholders(len(columns)) + `) ON CONFLICT(id) DO UPDATE SET ` +
		strings.Join(updates, ", ") + ` WHERE NOT ? OR (` + strings.Join(identityMatches, " AND ") + `)`
}

// encodeMeta / decodeMeta live in meta_json.go (JSON codec + the
// metaWire typed DTO).
// -- row scanners ---------------------------------------------------------
// scanNode scans a single query row and deserializes it into a basetypes.Node,
// decoding the JSON meta blob and restoring promoted columns.
func scanNode(scanner interface {
	Scan(...any) error
}) (*basetypes.Node, error) {
	return scanNodeWithDiagnosticCache(scanner, nil)
}

// scanNodeWithDiagnosticCache preserves full row decoding with stream-local diagnostic reuse.
func scanNodeWithDiagnosticCache(scanner interface {
	Scan(...any) error
}, cache *nodeDiagnosticReadCache) (*basetypes.Node, error) {
	return scanNodeProjection(scanner, cache, true)
}

// scanNodeWithoutValueFlowDiagnostics decodes stored node fields while leaving
// the diagnostic sidecar unread for graph consumers that do not use it.
func scanNodeWithoutValueFlowDiagnostics(scanner interface {
	Scan(...any) error
}) (*basetypes.Node, error) {
	return scanNodeProjection(scanner, nil, false)
}

func scanNodeProjection(scanner interface {
	Scan(...any) error
}, cache *nodeDiagnosticReadCache, includeValueFlowDiagnostics bool) (*basetypes.Node, error) {
	var (
		n                                   basetypes.Node
		metaBlob                            []byte
		sig, vis, doc                       sql.NullString
		argCount                            sql.NullString
		boundaryBlob                        []byte
		boundaryState                       sql.NullString
		diagnosticDigest, diagnosticPayload []byte
	)
	columns := []any{
		&n.ID, &n.Kind, &n.Name, &n.QualName, &n.FilePath,
		&n.StartLine, &n.StartCol, &n.EndLine, &n.EndCol, &n.Language,
		&n.ModuleClass, &n.ResolutionState, &n.DeclarationOrigin, &n.CallBoundaryKind,
		&n.RepoPrefix, &n.PkgName, &n.UnitID, &n.UnitKind, &n.WorkspaceID, &n.ProjectID, &n.ScopeID, &n.TypeName, &n.Ecosys, &n.Version, &n.SystemLayer, &argCount,
		&sig, &vis, &doc, &metaBlob, &boundaryBlob, &boundaryState,
		&diagnosticDigest,
	}
	if includeValueFlowDiagnostics {
		columns = append(columns, &diagnosticPayload)
	}
	err := scanner.Scan(columns...)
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
	if includeValueFlowDiagnostics {
		n.Meta, err = restoreNodeDiagnosticMetaWithCache(n.Meta, diagnosticDigest, diagnosticPayload, n.ScopeID, cache)
		if err != nil {
			return nil, err
		}
	} else if len(n.Meta) > 0 {
		delete(n.Meta, basetypes.MetaValueFlowDiagnostics)
		if len(n.Meta) == 0 {
			n.Meta = nil
		}
	}
	if len(boundaryBlob) > 0 {
		boundaries, derr := decodeAccessScopes(boundaryBlob)
		if derr != nil {
			return nil, derr
		}
		n.AccessScopes = boundaries
	} else {
		n.AccessScopes = []basetypes.AccessScopeFact{}
	}
	if boundaryState.Valid {
		n.AccessScopeState = basetypes.AccessScopeState(boundaryState.String)
	} else {
		n.AccessScopeState = basetypes.AccessScopeStateUnknown
	}
	if n.AccessScopeState == "" {
		n.AccessScopeState = basetypes.AccessScopeStateUnknown
	}
	if n.AccessScopeState == basetypes.AccessScopeStateUnknown || n.AccessScopeState == basetypes.AccessScopeStateParsed {
		return nil, fmt.Errorf("sqlite node access boundaries: state %q is not persistable", n.AccessScopeState)
	}
	if err := callable.NormalizeAccessScopes(&n); err != nil {
		return nil, fmt.Errorf("sqlite node access boundaries: %w", err)
	}
	if err := callable.ValidateIndexedAccessScopes(&n); err != nil {
		return nil, fmt.Errorf("sqlite node access boundaries: %w", err)
	}
	// Restore the promoted columns into Meta. They are authoritative for
	// rows written after the promotion; a NULL column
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
		e          basetypes.Edge
		metaBlob   []byte
		targetBlob []byte
		crossRepo  int64
		viasBlob   string
		argCount   sql.NullString
	)
	err := scanner.Scan(
		&e.From, &e.To, &e.Kind,
		&e.TargetModuleClass, &e.ResolutionState, &e.TargetRelation, &e.ResolutionEvidence, &e.CallBoundaryKind,
		&e.SourceFile, &e.Line, &e.SourceCol,
		&e.Origin,
		&crossRepo, &viasBlob, &e.Alias, &argCount, &metaBlob, &targetBlob,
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
	if err := decodeUnresolvedTarget(&e, targetBlob); err != nil {
		return nil, err
	}
	return &e, nil
}

func scanAuditNodeWithDiagnosticCache(cache *nodeDiagnosticReadCache) func(*sql.Rows, *basetypes.Node) error {
	return func(scanner *sql.Rows, node *basetypes.Node) error {
		*node = basetypes.Node{}
		var (
			metaBlob                            []byte
			sig, vis, doc                       sql.NullString
			argCount                            sql.NullString
			boundaryBlob                        []byte
			boundaryState                       sql.NullString
			diagnosticDigest, diagnosticPayload []byte
		)
		if err := scanner.Scan(
			&node.ID, &node.Kind, &node.Name, &node.QualName, &node.FilePath,
			&node.StartLine, &node.StartCol, &node.EndLine, &node.EndCol, &node.Language,
			&node.ModuleClass, &node.ResolutionState, &node.DeclarationOrigin, &node.CallBoundaryKind,
			&node.RepoPrefix, &node.PkgName, &node.UnitID, &node.UnitKind, &node.WorkspaceID, &node.ProjectID, &node.ScopeID, &node.TypeName, &node.Ecosys, &node.Version, &node.SystemLayer, &argCount,
			&sig, &vis, &doc, &metaBlob, &boundaryBlob, &boundaryState,
			&diagnosticDigest, &diagnosticPayload,
		); err != nil {
			return err
		}
		if argCount.Valid && argCount.String != "" {
			value, err := basetypes.ParseArityRange(argCount.String)
			if err != nil {
				return err
			}
			node.ArgCount = &value
		}
		metadata, err := decodeMetaForAudit(metaBlob)
		if err != nil {
			return err
		}
		if err := validateNodeDiagnosticMetaWithCache(metadata.hasValueFlowDiagnostics, diagnosticDigest, diagnosticPayload, node.ScopeID, cache); err != nil {
			return err
		}
		if len(boundaryBlob) > 0 {
			boundaries, err := decodeAccessScopes(boundaryBlob)
			if err != nil {
				return err
			}
			node.AccessScopes = boundaries
		} else {
			node.AccessScopes = []basetypes.AccessScopeFact{}
		}
		if boundaryState.Valid {
			node.AccessScopeState = basetypes.AccessScopeState(boundaryState.String)
		} else {
			node.AccessScopeState = basetypes.AccessScopeStateUnknown
		}
		if node.AccessScopeState == "" {
			node.AccessScopeState = basetypes.AccessScopeStateUnknown
		}
		if node.AccessScopeState == basetypes.AccessScopeStateUnknown || node.AccessScopeState == basetypes.AccessScopeStateParsed {
			return fmt.Errorf("sqlite node access boundaries: state %q is not persistable", node.AccessScopeState)
		}
		if err := callable.NormalizeAccessScopes(node); err != nil {
			return fmt.Errorf("sqlite node access boundaries: %w", err)
		}
		if err := callable.ValidateIndexedAccessScopes(node); err != nil {
			return fmt.Errorf("sqlite node access boundaries: %w", err)
		}
		return nil
	}
}

func scanAuditEdge(scanner *sql.Rows, edge *basetypes.Edge) error {
	*edge = basetypes.Edge{}
	var (
		metaBlob   []byte
		targetBlob []byte
		crossRepo  int64
		viasBlob   string
		argCount   sql.NullString
	)
	if err := scanner.Scan(
		&edge.From, &edge.To, &edge.Kind,
		&edge.TargetModuleClass, &edge.ResolutionState, &edge.TargetRelation, &edge.ResolutionEvidence, &edge.CallBoundaryKind,
		&edge.SourceFile, &edge.Line, &edge.SourceCol,
		&edge.Origin,
		&crossRepo, &viasBlob, &edge.Alias, &argCount, &metaBlob, &targetBlob,
	); err != nil {
		return err
	}
	edge.CrossRepo = crossRepo != 0
	if _, err := decodeVias(viasBlob); err != nil {
		return err
	}
	if argCount.Valid && argCount.String != "" {
		value, err := basetypes.ParseArityRange(argCount.String)
		if err != nil {
			return err
		}
		edge.ArgCount = &value
	}
	metadata, err := decodeMetaForAudit(metaBlob)
	if err != nil {
		return err
	}
	if metadata.queryCandidateBranch || metadata.resolverReason != "" {
		edge.Meta = make(map[string]any, 2)
		if metadata.queryCandidateBranch {
			edge.Meta[basetypes.MetaQueryCandidateBranch] = true
		}
		if metadata.resolverReason != "" {
			edge.Meta[basetypes.MetaResolverReason] = metadata.resolverReason
		}
	}
	return decodeUnresolvedTarget(edge, targetBlob)
}

// -- writes ---------------------------------------------------------------
// insertNodeLocked is the low-level node-insert logic: encodes meta, extracts promoted
