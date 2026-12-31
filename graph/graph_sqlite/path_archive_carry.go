package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	legacyPathArchiveSchemaVersion = 19
	unretainedArchiveSchemaVersion = 20
	retainedArchiveSchemaVersion   = 21
)

// CarryPathArchive refreshes the staging index archive from the currently published file.
// The caller holds the published file guard through this operation and final replacement.
func CarryPathArchive(ctx context.Context, published, staged string) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	oldPath, err := filepath.Abs(published)
	if err != nil {
		return err
	}
	newPath, err := filepath.Abs(staged)
	if err != nil {
		return err
	}
	oldInfo, err := os.Stat(oldPath)
	if err != nil {
		return err
	}
	newInfo, err := os.Stat(newPath)
	if err != nil {
		return err
	}
	if os.SameFile(oldInfo, newInfo) {
		return fmt.Errorf("sqlite path archive: publication source and destination refer to the same file")
	}
	db, err := sql.Open("sqlite", indexFileURI(newPath, "mode=rw&_pragma=foreign_keys(ON)&"+archiveBusyTimeout))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS previous_archive", indexFileURI(oldPath, "mode=ro")); err != nil {
		return err
	}
	carried, err := replaceStagedArchive(ctx, conn)
	if err != nil || !carried {
		return err
	}
	if _, err := conn.ExecContext(ctx, "DETACH DATABASE previous_archive"); err != nil {
		return err
	}
	return drainArchiveWAL(ctx, conn)
}

// replaceStagedArchive replaces the potentially stale archived rows in a private staged artifact.
func replaceStagedArchive(ctx context.Context, conn *sql.Conn) (bool, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var hasArchive bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM previous_archive.sqlite_master WHERE name='graph_paths' AND type='table')").Scan(&hasArchive); err != nil || !hasArchive {
		return false, err
	}
	var version int
	if err := tx.QueryRowContext(ctx, "SELECT schema_version FROM previous_archive.codeindex_meta WHERE id=1").Scan(&version); err != nil {
		return false, err
	}
	fromSQL, err := carriedPathsSQL(version)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM main.graph_paths"); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, fromSQL); err != nil {
		return false, err
	}
	if version >= retainedArchiveSchemaVersion {
		if _, err := tx.ExecContext(ctx, `INSERT INTO main.graph_path_holds(snapshot_id,path_id,owner_id)
			SELECT snapshot_id,path_id,owner_id FROM previous_archive.graph_path_holds`); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}

// carriedPathsSQL selects the versioned archive shape without renaming the original source locator.
func carriedPathsSQL(version int) (string, error) {
	const insert = "INSERT INTO main.graph_paths(snapshot_id,source_instance_id,graph_generation,path_id,path_data,created_at,expires_at) "
	switch version {
	case databaseSchemaVersion, retainedArchiveSchemaVersion, unretainedArchiveSchemaVersion:
		return insert + "SELECT snapshot_id,source_instance_id,graph_generation,path_id,path_data,created_at,expires_at FROM previous_archive.graph_paths", nil
	case legacyPathArchiveSchemaVersion:
		return insert + "SELECT snapshot_id,(SELECT index_instance_id FROM previous_archive.codeindex_meta WHERE id=1),graph_generation,path_id,path_data,created_at,expires_at FROM previous_archive.graph_paths", nil
	default:
		return "", fmt.Errorf("sqlite path archive: unsupported archive schema version %d", version)
	}
}

// drainArchiveWAL ensures a copied archive is present in the main staged SQLite file before publication.
func drainArchiveWAL(ctx context.Context, conn *sql.Conn) error {
	result, err := executeSQLiteCheckpoint(ctx, conn, CheckpointResult{Mode: CheckpointTruncate})
	if err != nil {
		return err
	}
	if !result.Complete() {
		return ErrCheckpointIncomplete
	}
	return nil
}

// CheckpointPublishedArchive drains committed archive frames before the published index file moves.
// The caller holds the published file guard and retains the existing graph reader admission rules.
func CheckpointPublishedArchive(ctx context.Context, published string) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	wal, err := os.Stat(published + "-wal")
	if errors.Is(err, os.ErrNotExist) || err == nil && wal.Size() == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	path, err := filepath.Abs(published)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", indexFileURI(path, "mode=rw&"+archiveBusyTimeout))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	var present bool
	if err := conn.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='graph_paths' AND type='table')").Scan(&present); err != nil {
		return err
	}
	if !present {
		return ErrCheckpointIncomplete
	}
	return drainArchiveWAL(ctx, conn)
}
