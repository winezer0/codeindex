// Package resultrefs owns bounded, snapshot-scoped references for published query results.
package resultrefs

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	_ "modernc.org/sqlite"
)

var (
	// ErrLimits indicates that registry retention or capacity is not positive.
	ErrLimits = errors.New("result reference registry requires positive retention and capacity")
	// ErrCapacity indicates that live references occupy the registry capacity.
	ErrCapacity = errors.New("result reference registry capacity exceeded")
	// ErrEndpoint identifies an endpoint without a canonical unresolved identity.
	ErrEndpoint = errors.New("result reference endpoint is not canonical unresolved")
	// ErrIncompletePath identifies a truncated path that cannot receive a path identity.
	ErrIncompletePath = errors.New("result reference path is truncated")
	// ErrUnavailable indicates an absent or expired published reference.
	ErrUnavailable = errors.New("result reference is absent or expired")
	// ErrGraphDatabase indicates that the registry path points to a main graph database.
	ErrGraphDatabase = errors.New("result references require a database separate from the main graph")
)

// Limits bounds live records, identity bytes, and the lifetime guaranteed at publication.
type Limits struct {
	Entries       int64
	IdentityBytes int64
	Retention     time.Duration
}

// Registry stores references in a database distinct from the code graph.
type Registry struct {
	db        *sql.DB
	mu        sync.Mutex
	namespace string
	limits    Limits
	now       func() time.Time
}

const registrySchema = `
CREATE TABLE IF NOT EXISTS result_ref_meta (
	id INTEGER PRIMARY KEY CHECK(id=1),
	namespace TEXT NOT NULL CHECK(length(namespace)>0)
);
CREATE TABLE IF NOT EXISTS result_refs (
	ordinal INTEGER PRIMARY KEY AUTOINCREMENT,
	snapshot TEXT NOT NULL,
	kind INTEGER NOT NULL,
	canonical TEXT NOT NULL,
	expires_ns INTEGER NOT NULL,
	UNIQUE(snapshot,kind,canonical)
);
CREATE INDEX IF NOT EXISTS result_refs_expiry ON result_refs(expires_ns);
CREATE TABLE IF NOT EXISTS result_ref_leases (
	lease_id TEXT NOT NULL,
	ordinal INTEGER NOT NULL,
	expires_ns INTEGER NOT NULL,
	PRIMARY KEY(lease_id,ordinal)
);
CREATE INDEX IF NOT EXISTS result_ref_leases_ordinal ON result_ref_leases(ordinal,expires_ns);
CREATE INDEX IF NOT EXISTS result_ref_leases_expiry ON result_ref_leases(expires_ns);
CREATE TABLE IF NOT EXISTS result_ref_usage (
	id INTEGER PRIMARY KEY CHECK(id=1),
	entries INTEGER NOT NULL,
	bytes INTEGER NOT NULL
);
INSERT INTO result_ref_usage(id,entries,bytes)
	SELECT 1,COUNT(*),COALESCE(SUM(length(CAST(snapshot AS BLOB))+length(CAST(canonical AS BLOB))),0)
	FROM result_refs WHERE NOT EXISTS (SELECT 1 FROM result_ref_usage WHERE id=1)
	ON CONFLICT(id) DO NOTHING;
CREATE TRIGGER IF NOT EXISTS result_refs_usage_insert AFTER INSERT ON result_refs BEGIN
	UPDATE result_ref_usage SET entries=entries+1,
	bytes=bytes+length(CAST(NEW.snapshot AS BLOB))+length(CAST(NEW.canonical AS BLOB)) WHERE id=1;
END;
CREATE TRIGGER IF NOT EXISTS result_refs_usage_delete AFTER DELETE ON result_refs BEGIN
	UPDATE result_ref_usage SET entries=entries-1,
	bytes=bytes-length(CAST(OLD.snapshot AS BLOB))-length(CAST(OLD.canonical AS BLOB)) WHERE id=1;
END;`

// Open opens a dedicated result database. Use ":memory:" for process-local results.
func Open(ctx context.Context, path string, limits Limits) (*Registry, error) {
	if limits.Entries <= 0 || limits.IdentityBytes <= 0 || limits.Retention <= 0 {
		return nil, ErrLimits
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	registry := &Registry{db: db, limits: limits, now: time.Now}
	if err := registry.initialize(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return registry, nil
}

// initialize installs the dedicated registry schema and its durable namespace.
func (r *Registry) initialize(ctx context.Context) error {
	var mainGraph bool
	if err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='codeindex_meta')`).Scan(&mainGraph); err != nil {
		return err
	}
	if mainGraph {
		return ErrGraphDatabase
	}
	for _, statement := range []string{`PRAGMA busy_timeout=5000`, registrySchema} {
		if _, err := r.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if _, err := r.db.ExecContext(ctx, `INSERT INTO result_ref_meta(id,namespace) VALUES(1,?) ON CONFLICT(id) DO NOTHING`, graph_store.NewSnapshotNamespace()); err != nil {
		return err
	}
	return r.db.QueryRowContext(ctx, `SELECT namespace FROM result_ref_meta WHERE id=1`).Scan(&r.namespace)
}

// Close releases the result database.
func (r *Registry) Close() error { return r.db.Close() }

// Namespace returns the durable identity of this result registry.
func (r *Registry) Namespace() string { return r.namespace }

var _ toolscontract.ResultReferenceStore = (*Registry)(nil)

type identity struct {
	kind      shortref.Kind
	canonical string
}

// PublishResultRefs atomically registers only the submitted result objects.
func (r *Registry) PublishResultRefs(ctx context.Context, request toolscontract.ResultReferenceRequest) (toolscontract.ResultReferences, error) {
	if request.ArchivePaths || request.ArchiveOwner != "" {
		return toolscontract.ResultReferences{}, toolscontract.ErrCapabilityUnavailable
	}
	if request.Snapshot == "" {
		return toolscontract.ResultReferences{}, toolscontract.ErrRevisionMismatch
	}
	identities, err := resultIdentities(request)
	if err != nil {
		return toolscontract.ResultReferences{}, err
	}
	bindings, err := r.publish(ctx, request.Snapshot, identities)
	if err != nil {
		return toolscontract.ResultReferences{}, err
	}
	return toolscontract.ResultReferences{Paths: bindings[:len(request.Paths)], Endpoints: bindings[len(request.Paths):]}, nil
}

// resultIdentities validates path continuity and endpoint identity before storage.
func resultIdentities(request toolscontract.ResultReferenceRequest) ([]identity, error) {
	identities := make([]identity, 0, len(request.Paths)+len(request.EndpointIDs))
	for _, path := range request.Paths {
		if path.Truncated {
			return nil, ErrIncompletePath
		}
		id, err := toolscontract.EvidencePathID(path)
		if err != nil {
			return nil, err
		}
		identities = append(identities, identity{shortref.Path, id})
	}
	for _, id := range request.EndpointIDs {
		if !basetypes.IsCanonicalUnresolvedTarget(id) {
			return nil, ErrEndpoint
		}
		identities = append(identities, identity{shortref.Endpoint, id})
	}
	return identities, nil
}

// publish serializes cleanup, registration, and capacity checking in one transaction.
func (r *Registry) publish(ctx context.Context, snapshot string, values []identity) ([]toolscontract.ReferenceBinding, error) {
	if len(values) == 0 {
		return nil, ctx.Err()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	now := r.now()
	if _, err := tx.ExecContext(ctx, `DELETE FROM result_ref_leases WHERE expires_ns<=?`, now.UnixNano()); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM result_refs WHERE expires_ns<=?
		AND NOT EXISTS (SELECT 1 FROM result_ref_leases WHERE ordinal=result_refs.ordinal)`, now.UnixNano()); err != nil {
		return nil, err
	}
	var entries, bytes int64
	if err := tx.QueryRowContext(ctx, `SELECT entries,bytes FROM result_ref_usage WHERE id=1`).Scan(&entries, &bytes); err != nil {
		return nil, err
	}
	scope := toolscontract.ReferenceScope{Namespace: r.namespace, Snapshot: snapshot}
	ordinals := make(map[identity]int64, len(values))
	unique := make([]identity, 0, len(values))
	for _, value := range values {
		if _, seen := ordinals[value]; !seen {
			unique = append(unique, value)
			ordinals[value] = 0
		}
	}
	expires := now.Add(r.limits.Retention).UnixNano()
	for chunk := range slices.Chunk(unique, resultPublishChunk) {
		if err := renewReferences(ctx, tx, snapshot, expires, chunk, ordinals); err != nil {
			return nil, err
		}
	}
	missing := make([]identity, 0)
	for _, value := range unique {
		if ordinals[value] != 0 {
			continue
		}
		size := int64(len(snapshot)) + int64(len(value.canonical))
		if entries >= r.limits.Entries || size > r.limits.IdentityBytes-bytes {
			return nil, ErrCapacity
		}
		entries++
		bytes += size
		missing = append(missing, value)
	}
	for chunk := range slices.Chunk(missing, resultPublishChunk) {
		if err := insertReferences(ctx, tx, snapshot, expires, chunk, ordinals); err != nil {
			return nil, err
		}
	}
	cache := make(map[identity]toolscontract.ReferenceBinding, len(unique))
	bindings := make([]toolscontract.ReferenceBinding, 0, len(values))
	for _, value := range values {
		binding, found := cache[value]
		if !found {
			ref, err := shortref.Encode(value.kind, ordinals[value])
			if err != nil {
				return nil, err
			}
			binding = toolscontract.ReferenceBinding{Reference: toolscontract.ShortReference{Scope: scope, Value: ref}, CanonicalID: value.canonical}
			cache[value] = binding
		}
		bindings = append(bindings, binding)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return bindings, nil
}

// ResolveRefs resolves result identities without modifying the result or graph database.
func (r *Registry) ResolveRefs(ctx context.Context, scope toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) ([]toolscontract.ReferenceBinding, error) {
	if err := scope.Validate(toolscontract.ReferenceScope{Namespace: r.namespace, Snapshot: scope.Snapshot}); err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	results := make([]toolscontract.ReferenceBinding, len(requests))
	positions := make(map[int64][]int, len(requests))
	ordinals := make([]int64, 0, len(requests))
	for i, request := range requests {
		result := &results[i]
		result.Reference = request.Reference
		if request.Kind != shortref.Path && request.Kind != shortref.Endpoint {
			result.Err = shortref.ErrInvalid
			continue
		}
		ordinal, err := request.Reference.Ordinal(scope, request.Kind)
		if err != nil {
			result.Err = err
			continue
		}
		if _, found := positions[ordinal]; !found {
			ordinals = append(ordinals, ordinal)
		}
		positions[ordinal] = append(positions[ordinal], i)
		result.Err = ErrUnavailable
	}
	now := r.now().UnixNano()
	for chunk := range slices.Chunk(ordinals, 256) {
		if err := resolveChunk(ctx, tx, scope.Snapshot, now, chunk, func(ordinal int64, kind shortref.Kind, canonical string) {
			for _, index := range positions[ordinal] {
				if requests[index].Kind == kind {
					results[index].CanonicalID, results[index].Err = canonical, nil
				}
			}
		}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return results, nil
}

func resolveChunk(ctx context.Context, tx *sql.Tx, snapshot string, now int64, ordinals []int64, accept func(int64, shortref.Kind, string)) error {
	args := make([]any, 0, len(ordinals)+3)
	args = append(args, snapshot, now, now)
	for _, ordinal := range ordinals {
		args = append(args, ordinal)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ordinals)), ",")
	rows, err := tx.QueryContext(ctx, `SELECT ordinal,kind,canonical FROM result_refs
		WHERE snapshot=? AND `+referenceRetainedSQL+` AND ordinal IN (`+placeholders+`)`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ordinal int64
		var kind shortref.Kind
		var canonical string
		if err := rows.Scan(&ordinal, &kind, &canonical); err != nil {
			return err
		}
		accept(ordinal, kind, canonical)
	}
	return rows.Err()
}
