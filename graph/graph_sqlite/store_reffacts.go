package graph_sqlite

import (
	"context"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// Compile-time assertions that the SQLite Store satisfies the optional
// reference-facts persistence capability. Persisting resolved-reference facts
// in the same backend the graph lives in makes a reference's resolution an
// auditable, diffable record and a warm-restart seed.
var (
	_ graph_store.RefFactsWriter = (*Store)(nil)
	_ graph_store.RefFactsReader = (*Store)(nil)
)

// refFactChunk bounds rows per multi-row INSERT. 13 params/row; 70 rows = 910
// host params, under SQLite's 999 default.
const refFactChunk = 70

// candidate-list separator (unit separator — never appears in identifiers).
const refFactCandSep = "\x1f"

func encodeCandidates(c []string) string { return strings.Join(c, refFactCandSep) }

func decodeCandidates(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, refFactCandSep)
}

// BulkSetRefFacts persists resolved-reference facts for one scope in a
// single transaction, chunked under the host-parameter limit. Idempotent on
// (scope_id, from_id, to_id, kind, line). Empty input is a no-op.
func (s *Store) BulkSetRefFactsContext(ctx context.Context, scopeID string, facts []graph_store.RefFact) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(facts) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("reference facts: scope ID is required")
	}
	codeScope, err := s.requireRegisteredScope(scopeID)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("ref_facts_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	for start := 0; start < len(facts); start += refFactChunk {
		if err := contextErr(ctx); err != nil {
			return err
		}
		end := start + refFactChunk
		if end > len(facts) {
			end = len(facts)
		}
		batch := facts[start:end]
		args := make([]any, 0, len(batch)*13)
		stmt := make([]byte, 0, 96+len(batch)*24)
		stmt = append(stmt, "INSERT OR REPLACE INTO ref_facts (workspace_id, repository_id, scope_id, repo_prefix, from_id, to_id, kind, ref_name, line, origin, candidates, file_path, lang) VALUES "...)
		for i, f := range batch {
			canonicalPath, err := scope.NormalizeRepositoryPath(f.FilePath)
			if err != nil {
				return err
			}
			f.FilePath = canonicalPath
			f.ScopeID = codeScope.ScopeID
			f.WorkspaceID = codeScope.WorkspaceID
			f.RepositoryID = codeScope.RepositoryID
			f.RepoPrefix = codeScope.RepoPrefix
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"...)
			args = append(args, f.WorkspaceID, f.RepositoryID, scopeID, f.RepoPrefix, f.FromID, f.ToID, f.Kind, f.RefName, f.Line, f.Origin, encodeCandidates(f.Candidates), f.FilePath, f.Lang)
		}
		if _, err := tx.ExecContext(ctx, string(stmt), args...); err != nil {
			return backendErr("ref_facts_upsert", err)
		}
	}
	return backendErr("ref_facts_commit", tx.Commit())
}

// DeleteRefFactsByFiles drops all facts sourced in the supplied files for one
// scope, chunked into `file_path IN (…)` DELETEs. Empty input is a no-op.
func (s *Store) DeleteRefFactsByFilesContext(ctx context.Context, scopeID string, files []string) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	if len(files) == 0 {
		return nil
	}
	if scopeID == "" {
		return fmt.Errorf("reference facts: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return err
	}
	canonicalFiles, err := canonicalRefFactFiles(files)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return backendErr("ref_facts_delete_begin", err)
	}
	defer tx.Rollback() //nolint:errcheck // rollback after Commit is a no-op

	for start := 0; start < len(canonicalFiles); start += refFactChunk {
		if err := contextErr(ctx); err != nil {
			return err
		}
		end := start + refFactChunk
		if end > len(canonicalFiles) {
			end = len(canonicalFiles)
		}
		chunk := canonicalFiles[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 64+len(chunk)*2)
		stmt = append(stmt, "DELETE FROM ref_facts WHERE scope_id = ? AND file_path IN ("...)
		for i, f := range chunk {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, '?')
			args = append(args, f)
		}
		stmt = append(stmt, ')')
		if _, err := tx.ExecContext(ctx, string(stmt), args...); err != nil {
			return backendErr("ref_facts_delete", err)
		}
	}
	return backendErr("ref_facts_delete_commit", tx.Commit())
}

// LoadRefFactsByFiles returns the persisted facts for one scope, scoped
// to the given files (all files when files is empty). Always non-nil.
func (s *Store) LoadRefFactsByFilesContext(ctx context.Context, scopeID string, files []string) ([]graph_store.RefFact, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	if scopeID == "" {
		return nil, fmt.Errorf("reference facts: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return nil, err
	}
	canonicalFiles, err := canonicalRefFactFiles(files)
	if err != nil {
		return nil, err
	}
	out := []graph_store.RefFact{}
	scan := func(query string, args ...any) error {
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return backendErr("ref_facts_by_files", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			if err := contextErr(ctx); err != nil {
				return err
			}
			var f graph_store.RefFact
			var cand string
			if err := rows.Scan(&f.WorkspaceID, &f.RepositoryID, &f.ScopeID, &f.RepoPrefix, &f.FromID, &f.ToID, &f.Kind, &f.RefName, &f.Line, &f.Origin, &cand, &f.FilePath, &f.Lang); err != nil {
				return backendErr("ref_facts_by_files_scan", err)
			}
			f.Candidates = decodeCandidates(cand)
			out = append(out, f)
		}
		return backendErr("ref_facts_by_files_rows", rows.Err())
	}
	const cols = `workspace_id, repository_id, scope_id, repo_prefix, from_id, to_id, kind, ref_name, line, origin, candidates, file_path, lang`
	if len(canonicalFiles) == 0 {
		if err := scan(`SELECT `+cols+` FROM ref_facts WHERE scope_id = ?`, scopeID); err != nil {
			return nil, err
		}
		return out, nil
	}
	for start := 0; start < len(canonicalFiles); start += refFactChunk {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		end := start + refFactChunk
		if end > len(canonicalFiles) {
			end = len(canonicalFiles)
		}
		chunk := canonicalFiles[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 96+len(chunk)*2)
		stmt = append(stmt, "SELECT "+cols+" FROM ref_facts WHERE scope_id = ? AND file_path IN ("...)
		for i, f := range chunk {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, '?')
			args = append(args, f)
		}
		stmt = append(stmt, ')')
		if err := scan(string(stmt), args...); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// LoadRefFactsByTargets returns the persisted facts that resolve TO any of
// the given node IDs for one scope, grouped by source file path — the
// reverse lookup incremental re-resolution uses to find the files that
// referenced a changed symbol after its live in-edges were evicted. Served by
// the ref_facts_by_target index, chunked under the host-parameter limit.
// Always non-nil; empty input is a no-op.
func (s *Store) LoadRefFactsByTargetsContext(ctx context.Context, scopeID string, targetIDs []string) (map[string][]graph_store.RefFact, error) {
	if err := contextErr(ctx); err != nil {
		return nil, err
	}
	out := map[string][]graph_store.RefFact{}
	if len(targetIDs) == 0 {
		return out, nil
	}
	if scopeID == "" {
		return nil, fmt.Errorf("reference facts: scope ID is required")
	}
	if _, err := s.requireRegisteredScope(scopeID); err != nil {
		return nil, err
	}
	const cols = `workspace_id, repository_id, scope_id, repo_prefix, from_id, to_id, kind, ref_name, line, origin, candidates, file_path, lang`
	for start := 0; start < len(targetIDs); start += refFactChunk {
		if err := contextErr(ctx); err != nil {
			return nil, err
		}
		end := start + refFactChunk
		if end > len(targetIDs) {
			end = len(targetIDs)
		}
		chunk := targetIDs[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, scopeID)
		stmt := make([]byte, 0, 96+len(chunk)*2)
		stmt = append(stmt, "SELECT "+cols+" FROM ref_facts WHERE scope_id = ? AND to_id IN ("...)
		for i, id := range chunk {
			if i > 0 {
				stmt = append(stmt, ',')
			}
			stmt = append(stmt, '?')
			args = append(args, id)
		}
		stmt = append(stmt, ')')
		rows, err := s.db.QueryContext(ctx, string(stmt), args...)
		if err != nil {
			return nil, backendErr("ref_facts_by_targets", err)
		}
		for rows.Next() {
			if err := contextErr(ctx); err != nil {
				_ = rows.Close()
				return nil, err
			}
			var f graph_store.RefFact
			var cand string
			if err := rows.Scan(&f.WorkspaceID, &f.RepositoryID, &f.ScopeID, &f.RepoPrefix, &f.FromID, &f.ToID, &f.Kind, &f.RefName, &f.Line, &f.Origin, &cand, &f.FilePath, &f.Lang); err != nil {
				_ = rows.Close()
				return nil, backendErr("ref_facts_by_targets_scan", err)
			}
			f.Candidates = decodeCandidates(cand)
			out[f.FilePath] = append(out[f.FilePath], f)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, backendErr("ref_facts_by_targets_rows", err)
		}
	}
	return out, nil
}

func canonicalRefFactFiles(files []string) ([]string, error) {
	canonical := make([]string, len(files))
	for i, file := range files {
		value, err := scope.NormalizeRepositoryPath(file)
		if err != nil {
			return nil, err
		}
		canonical[i] = value
	}
	return canonical, nil
}
