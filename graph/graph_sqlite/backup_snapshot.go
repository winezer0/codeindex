package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"modernc.org/sqlite"
)

// CopyIndexSnapshot uses SQLite's online backup to include committed WAL frames.
// The destination must be absent. Only the caller-owned destination is removed on failure.
func CopyIndexSnapshot(ctx context.Context, source, destination string) (err error) {
	if err := contextErr(ctx); err != nil {
		return err
	}
	source, err = filepath.Abs(source)
	if err != nil {
		return err
	}
	destination, err = filepath.Abs(destination)
	if err != nil {
		return err
	}
	owned := false
	defer func() {
		if err != nil && owned {
			for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
				if removeErr := os.Remove(destination + suffix); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
					err = errors.Join(err, removeErr)
				}
			}
		}
	}()
	db, err := sql.Open("sqlite", indexFileURI(source, "mode=ro&"+archiveBusyTimeout))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	var version int
	if err := conn.QueryRowContext(ctx, "SELECT schema_version FROM codeindex_meta WHERE id=1").Scan(&version); err != nil {
		return err
	}
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	owned = true
	if err := file.Close(); err != nil {
		return err
	}
	return conn.Raw(func(driverConn any) error {
		source, ok := driverConn.(interface {
			NewBackup(string) (*sqlite.Backup, error)
		})
		if !ok {
			return fmt.Errorf("sqlite index snapshot: driver does not support online backup")
		}
		backup, err := source.NewBackup(indexFileURI(destination, "mode=rw"))
		if err != nil {
			return err
		}
		return copyBackupPages(ctx, backup)
	})
}

// copyBackupPages keeps cancellation responsive while SQLite copies a consistent snapshot.
func copyBackupPages(ctx context.Context, backup *sqlite.Backup) (err error) {
	defer func() { err = errors.Join(err, backup.Finish()) }()
	const pageBatch = 256
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		more, err := backup.Step(pageBatch)
		if err != nil || !more {
			return err
		}
	}
}
