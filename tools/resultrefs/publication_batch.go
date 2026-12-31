package resultrefs

import (
	"context"
	"database/sql"
	"strings"
)

// Four SQL parameters per inserted record keep each batch below 999 variables.
const resultPublishChunk = 240

func renewReferences(ctx context.Context, tx *sql.Tx, snapshot string, expires int64, values []identity, ordinals map[identity]int64) error {
	args := make([]any, 0, 2+2*len(values))
	for _, value := range values {
		args = append(args, value.kind, value.canonical)
	}
	args = append(args, expires, snapshot)
	tuples := strings.TrimSuffix(strings.Repeat("(?,?),", len(values)), ",")
	return readPublishedOrdinals(ctx, tx, ordinals, `WITH requested(kind,canonical) AS (VALUES `+tuples+`)
		UPDATE result_refs SET expires_ns=MAX(expires_ns,?) WHERE ordinal IN (
			SELECT existing.ordinal FROM requested CROSS JOIN result_refs AS existing
			WHERE existing.snapshot=? AND existing.kind=requested.kind AND existing.canonical=requested.canonical
		) RETURNING ordinal,kind,canonical`, args...)
}

func insertReferences(ctx context.Context, tx *sql.Tx, snapshot string, expires int64, values []identity, ordinals map[identity]int64) error {
	args := make([]any, 0, 4*len(values))
	for _, value := range values {
		args = append(args, snapshot, value.kind, value.canonical, expires)
	}
	tuples := strings.TrimSuffix(strings.Repeat("(?,?,?,?),", len(values)), ",")
	return readPublishedOrdinals(ctx, tx, ordinals, `INSERT INTO result_refs(snapshot,kind,canonical,expires_ns)
		VALUES `+tuples+` RETURNING ordinal,kind,canonical`, args...)
}

func readPublishedOrdinals(ctx context.Context, tx *sql.Tx, ordinals map[identity]int64, statement string, args ...any) error {
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ordinal int64
		var value identity
		if err := rows.Scan(&ordinal, &value.kind, &value.canonical); err != nil {
			return err
		}
		ordinals[value] = ordinal
	}
	return rows.Err()
}
