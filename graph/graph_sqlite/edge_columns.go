package graph_sqlite

import "database/sql"

var edgeColumns = []struct {
	name string
	ddl  string
}{
	{"via", "via TEXT NOT NULL DEFAULT ''"},
}

// ensureEdgeColumns adds edge columns introduced after the initial schema.
func ensureEdgeColumns(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(edges)`)
	if err != nil {
		return err
	}
	existing := make(map[string]bool)
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, ctype      string
			dflt             sql.NullString
		)
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, c := range edgeColumns {
		if existing[c.name] {
			continue
		}
		if _, err := db.Exec(`ALTER TABLE edges ADD COLUMN ` + c.ddl); err != nil {
			return err
		}
	}
	return nil
}
