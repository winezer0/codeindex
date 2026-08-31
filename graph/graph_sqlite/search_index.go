package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
)

const searchIndexVersion = 3

var errSearchIndexUnavailable = errors.New("sqlite search index is unavailable")

func ensureSearchIndex(db *sql.DB, fresh bool) error {
	if !fresh {
		return repairSearchIndexIfNeeded(db)
	}
	statements := []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS node_search_fts USING fts5(
			node_id UNINDEXED, repo_prefix UNINDEXED, kind UNINDEXED,
			language UNINDEXED, name, qual_name, file_path, doc,
			tokenize='unicode61'
		)`,
		`CREATE TRIGGER IF NOT EXISTS nodes_search_ai AFTER INSERT ON nodes BEGIN
			INSERT INTO node_search_fts(node_id, repo_prefix, kind, language, name, qual_name, file_path, doc)
			VALUES (new.id, new.repo_prefix, new.kind, new.language, new.name, new.qual_name, new.file_path, COALESCE(new.doc, ''));
		END`,
		`CREATE TRIGGER IF NOT EXISTS nodes_search_ad AFTER DELETE ON nodes BEGIN
			DELETE FROM node_search_fts WHERE node_id = old.id;
		END`,
		`CREATE TRIGGER IF NOT EXISTS nodes_search_au AFTER UPDATE ON nodes BEGIN
			DELETE FROM node_search_fts WHERE node_id = old.id;
			INSERT INTO node_search_fts(node_id, repo_prefix, kind, language, name, qual_name, file_path, doc)
			VALUES (new.id, new.repo_prefix, new.kind, new.language, new.name, new.qual_name, new.file_path, COALESCE(new.doc, ''));
		END`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("create search index: %w", err)
		}
	}
	if err := rebuildSearchIndex(db); err != nil {
		return err
	}
	return nil
}

// repairSearchIndexIfNeeded rebuilds the FTS projection when it diverges from nodes.
func repairSearchIndexIfNeeded(db *sql.DB) error {
	var nodeCount, ftsCount, distinctCount, missingCount, orphanCount, duplicateGroups int
	queries := []struct {
		dest *int
		sql  string
	}{
		{&nodeCount, `SELECT COUNT(*) FROM nodes`},
		{&ftsCount, `SELECT COUNT(*) FROM node_search_fts`},
		{&distinctCount, `SELECT COUNT(DISTINCT node_id) FROM node_search_fts`},
		{&missingCount, `SELECT COUNT(*) FROM nodes n LEFT JOIN node_search_fts f ON f.node_id = n.id WHERE f.node_id IS NULL`},
		{&orphanCount, `SELECT COUNT(*) FROM node_search_fts f LEFT JOIN nodes n ON n.id = f.node_id WHERE n.id IS NULL`},
		{&duplicateGroups, `SELECT COUNT(*) FROM (SELECT node_id FROM node_search_fts GROUP BY node_id HAVING COUNT(*) > 1)`},
	}
	for _, query := range queries {
		if err := db.QueryRow(query.sql).Scan(query.dest); err != nil {
			return fmt.Errorf("check search index consistency: %w", err)
		}
	}
	if ftsCount == nodeCount && distinctCount == nodeCount && missingCount == 0 && orphanCount == 0 && duplicateGroups == 0 {
		return nil
	}
	if err := rebuildSearchIndex(db); err != nil {
		return err
	}
	return verifySearchIndex(db)
}

// verifySearchIndex confirms that the FTS projection is a one-row-per-node index.
func verifySearchIndex(db *sql.DB) error {
	var nodeCount, ftsCount, distinctCount, missingCount, orphanCount, duplicateGroups int
	checks := []struct {
		dest *int
		sql  string
	}{
		{&nodeCount, `SELECT COUNT(*) FROM nodes`},
		{&ftsCount, `SELECT COUNT(*) FROM node_search_fts`},
		{&distinctCount, `SELECT COUNT(DISTINCT node_id) FROM node_search_fts`},
		{&missingCount, `SELECT COUNT(*) FROM nodes n LEFT JOIN node_search_fts f ON f.node_id = n.id WHERE f.node_id IS NULL`},
		{&orphanCount, `SELECT COUNT(*) FROM node_search_fts f LEFT JOIN nodes n ON n.id = f.node_id WHERE n.id IS NULL`},
		{&duplicateGroups, `SELECT COUNT(*) FROM (SELECT node_id FROM node_search_fts GROUP BY node_id HAVING COUNT(*) > 1)`},
	}
	for _, check := range checks {
		if err := db.QueryRow(check.sql).Scan(check.dest); err != nil {
			return fmt.Errorf("verify search index consistency: %w", err)
		}
	}
	if ftsCount != nodeCount || distinctCount != nodeCount || missingCount != 0 || orphanCount != 0 || duplicateGroups != 0 {
		return fmt.Errorf("search index consistency failed: nodes=%d fts=%d distinct=%d missing=%d orphan=%d duplicate_groups=%d", nodeCount, ftsCount, distinctCount, missingCount, orphanCount, duplicateGroups)
	}
	return nil
}
func rebuildSearchIndex(db *sql.DB) error {
	if _, err := db.Exec(`DELETE FROM node_search_fts`); err != nil {
		return fmt.Errorf("clear search index: %w", err)
	}
	_, err := db.Exec(`INSERT INTO node_search_fts(node_id, repo_prefix, kind, language, name, qual_name, file_path, doc)
		SELECT id, repo_prefix, kind, language, name, qual_name, file_path, COALESCE(doc, '') FROM nodes`)
	if err != nil {
		return fmt.Errorf("rebuild search index: %w", err)
	}
	return nil
}

// SearchIndexAvailableContext reports whether the current database contains the FTS index.
func (s *Store) SearchIndexAvailableContext(ctx context.Context) (bool, error) {
	if s == nil || s.db == nil {
		return false, nil
	}
	if err := contextErr(ctx); err != nil {
		return false, err
	}
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'node_search_fts'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, backendErr("search_index_available", err)
	}
	return name == "node_search_fts", contextErr(ctx)
}

// SearchSymbolsContext searches the SQLite FTS5 index and applies repository,
// language, and node-kind filters before returning ranked node IDs.
func (s *Store) SearchSymbolsContext(ctx context.Context, query graph_store.SymbolQuery) ([]graph_store.SymbolHit, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	terms := ftsTerms(query.Query)
	if terms == "" {
		return nil, nil
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 400 {
		limit = 400
	}
	parts := []string{"node_search_fts MATCH ?"}
	args := []any{terms}
	if query.RepoPrefix != "" {
		parts = append(parts, "repo_prefix = ?")
		args = append(args, query.RepoPrefix)
	}
	if query.Language != "" {
		parts = append(parts, "language = ?")
		args = append(args, query.Language)
	}
	if len(query.Kinds) > 0 {
		placeholders := make([]string, len(query.Kinds))
		for index, kind := range query.Kinds {
			placeholders[index] = "?"
			args = append(args, string(kind))
		}
		parts = append(parts, "kind IN ("+strings.Join(placeholders, ",")+")")
	}
	args = append(args, limit)
	sqlQuery := `SELECT node_id, bm25(node_search_fts) FROM node_search_fts WHERE ` +
		strings.Join(parts, " AND ") + ` ORDER BY bm25(node_search_fts), node_id LIMIT ?`
	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "no such table") {
			return nil, backendErr("search_index_unavailable", errSearchIndexUnavailable)
		}
		return nil, backendErr("search_symbols", err)
	}
	defer rows.Close()
	result := make([]graph_store.SymbolHit, 0, limit)
	for rows.Next() {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		var nodeID string
		var rank float64
		if err := rows.Scan(&nodeID, &rank); err != nil {
			return nil, backendErr("search_symbols_scan", err)
		}
		result = append(result, graph_store.SymbolHit{NodeID: nodeID, Score: bm25Score(rank)})
	}
	if err := rows.Err(); err != nil {
		return nil, backendErr("search_symbols_rows", err)
	}
	return result, nil
}
func ftsTerms(query string) string {
	parts := strings.Fields(strings.TrimSpace(query))
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ReplaceAll(part, `"`, `""`)
		if part != "" {
			quoted = append(quoted, `"`+part+`"*`)
		}
	}
	return strings.Join(quoted, " OR ")
}
func bm25Score(rank float64) float64 {
	if math.IsNaN(rank) || math.IsInf(rank, 0) {
		return 0
	}
	if rank < 0 {
		rank = -rank
	}
	return 1 / (1 + rank)
}

var _ graph_store.ContextSymbolSearcher = (*Store)(nil)
var _ graph_store.ContextSearchIndexCapability = (*Store)(nil)
