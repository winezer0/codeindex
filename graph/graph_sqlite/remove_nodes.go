package graph_sqlite

import "context"

// removeNodesByIDContext removes nodes, touching edges, and node-keyed enrichment rows in one transaction.
func (s *Store) removeNodesByIDContext(ctx context.Context, ids []string) (int, int, error) {
	if err := contextErr(ctx); err != nil {
		return 0, 0, err
	}
	if len(ids) == 0 {
		return 0, 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	seen := make(map[string]struct{}, len(ids))
	nodesRemoved, edgesRemoved := 0, 0
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE id = ?`, id).Scan(&exists); err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
		if exists == 0 {
			continue
		}
		result, err := tx.ExecContext(ctx, `DELETE FROM edges WHERE from_id = ? OR to_id = ?`, id, id)
		if err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
		removed, err := result.RowsAffected()
		if err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
		edgesRemoved += int(removed)
		for _, table := range []string{"constant_values", "churn_enrichment", "coverage_enrichment", "release_enrichment", "blame_enrichment"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE node_id = ?`, id); err != nil {
				_ = tx.Rollback()
				return 0, 0, err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM ref_facts WHERE from_id = ? OR to_id = ?`, id, id); err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
		result, err = tx.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id)
		if err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
		removed, err = result.RowsAffected()
		if err != nil {
			_ = tx.Rollback()
			return 0, 0, err
		}
		nodesRemoved += int(removed)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return nodesRemoved, edgesRemoved, contextErr(ctx)
}
