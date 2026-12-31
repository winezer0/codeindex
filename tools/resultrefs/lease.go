package resultrefs

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/winezer0/codeindex/shortref"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const referenceRetainedSQL = `(expires_ns>? OR EXISTS (
	SELECT 1 FROM result_ref_leases WHERE ordinal=result_refs.ordinal AND expires_ns>?))`

var _ toolscontract.ResultReferenceLeaser = (*Registry)(nil)

type resultLease struct {
	registry *Registry
	id       string
	expiry   time.Time
}

func (lease *resultLease) ExpiresAt() time.Time { return lease.expiry }

// Release is idempotent across retries and removes only this holder's records.
func (lease *resultLease) Release(ctx context.Context) error {
	if lease.id == "" {
		return nil
	}
	_, err := lease.registry.db.ExecContext(ctx, `DELETE FROM result_ref_leases WHERE lease_id=?`, lease.id)
	return err
}

// LeaseResultRefs holds the entire batch across registry connections and processes.
// Abandoned leases expire under the same configured retention as publication.
func (r *Registry) LeaseResultRefs(ctx context.Context, scope toolscontract.ReferenceScope, requests []toolscontract.ReferenceLookup) (toolscontract.ResultReferenceLease, error) {
	if err := scope.Validate(toolscontract.ReferenceScope{Namespace: r.namespace, Snapshot: scope.Snapshot}); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	type key struct {
		ordinal int64
		kind    shortref.Kind
	}
	seen := make(map[key]struct{}, len(requests))
	keys := make([]key, 0, len(requests))
	for _, request := range requests {
		if request.Kind != shortref.Path && request.Kind != shortref.Endpoint {
			return nil, shortref.ErrInvalid
		}
		ordinal, err := request.Reference.Ordinal(scope, request.Kind)
		if err != nil {
			return nil, err
		}
		entry := key{ordinal, request.Kind}
		if _, exists := seen[entry]; !exists {
			seen[entry] = struct{}{}
			keys = append(keys, entry)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	lease := &resultLease{registry: r, expiry: now.Add(r.limits.Retention)}
	if len(keys) == 0 {
		return lease, nil
	}
	lease.id = rand.Text()
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM result_ref_leases WHERE expires_ns<=?`, now.UnixNano()); err != nil {
		return nil, err
	}
	for _, entry := range keys {
		result, err := tx.ExecContext(ctx, `INSERT INTO result_ref_leases(lease_id,ordinal,expires_ns)
			SELECT ?,ordinal,? FROM result_refs WHERE ordinal=? AND kind=? AND snapshot=? AND `+referenceRetainedSQL,
			lease.id, lease.expiry.UnixNano(), entry.ordinal, entry.kind, scope.Snapshot, now.UnixNano(), now.UnixNano())
		if err != nil {
			return nil, err
		}
		added, err := result.RowsAffected()
		if err != nil {
			return nil, err
		}
		if added != 1 {
			return nil, ErrUnavailable
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return lease, nil
}
