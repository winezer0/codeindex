package graph_sqlite

import (
	"context"
	"hash/maphash"

	"github.com/winezer0/parser/basetypes"
)

const (
	privateSchemaVersionSQL      = `PRAGMA schema_version`
	shadowMembershipWords        = 1 << 18 // Two MiB, independent of graph size.
	shadowMembershipMask         = shadowMembershipWords*64 - 1
	shadowMembershipMinimumBatch = 1024
)

// shadowEdgeMembership may prove absence only in an exclusively owned, initially empty transaction.
// Positive answers always use the existing SQLite lookup and merge. Bits are never deleted.
type shadowEdgeMembership struct {
	qualified     bool
	started       bool
	schemaVersion int
	seed          maphash.Seed
	bits          []uint64
}

// prepareShadowEdgeMembership disables the proof when schema ownership changes or a small load starts.
func (s *Store) prepareShadowEdgeMembership(ctx context.Context, count int) error {
	m := &s.shadowEdges
	if !m.qualified || count == 0 {
		return nil
	}
	var version int
	if err := s.shadowTx.QueryRowContext(ctx, privateSchemaVersionSQL).Scan(&version); err != nil {
		return err
	}
	if version != m.schemaVersion {
		*m = shadowEdgeMembership{}
		return nil
	}
	if !m.started {
		m.started = true
		if count < shadowMembershipMinimumBatch {
			*m = shadowEdgeMembership{}
			return nil
		}
		m.bits = make([]uint64, shadowMembershipWords)
		m.seed = maphash.MakeSeed()
	}
	return nil
}

// hash uses the exact persisted lookup columns, including relation and alias identity.
func (m *shadowEdgeMembership) hash(key basetypes.EdgeKey) uint64 {
	return maphash.Comparable(m.seed, key)
}

// maybe returns false only when a successfully written identity cannot be present.
func (m *shadowEdgeMembership) maybe(hash uint64) bool {
	a, b := hash&shadowMembershipMask, (hash>>32)&shadowMembershipMask
	return m.bits[a/64]&(uint64(1)<<(a%64)) != 0 && m.bits[b/64]&(uint64(1)<<(b%64)) != 0
}

// add records committed-to-the-shadow-statement writes; rollback discards the entire filter.
func (m *shadowEdgeMembership) add(hash uint64) {
	a, b := hash&shadowMembershipMask, (hash>>32)&shadowMembershipMask
	m.bits[a/64] |= uint64(1) << (a % 64)
	m.bits[b/64] |= uint64(1) << (b % 64)
}
