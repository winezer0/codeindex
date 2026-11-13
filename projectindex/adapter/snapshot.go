package adapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/tools/queryserv"
)

// snapshotBackend owns a private read-only copy so consumers never pin the published index file.
type snapshotBackend struct {
	queryserv.PublicationBackend
	directory string
}

// Close releases SQLite handles before removing the consumer snapshot.
func (backend *snapshotBackend) Close() error {
	return errors.Join(backend.PublicationBackend.Close(), os.RemoveAll(backend.directory))
}

// openSnapshot validates a detached copy before exposing it to an audit query owner.
func openSnapshot(ctx context.Context, path string) (queryserv.PublicationBackend, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	directory, err := os.MkdirTemp("", "codeindex-reader-*")
	if err != nil {
		return nil, err
	}
	copied := filepath.Join(directory, "codeindex.sqlite")
	if err = copyIndex(ctx, path, copied); err != nil {
		return nil, errors.Join(err, os.RemoveAll(directory))
	}
	if err := ctx.Err(); err != nil {
		return nil, errors.Join(err, os.RemoveAll(directory))
	}
	backend, err := graph_sqlite.OpenReadOnlyValidated(copied)
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(directory))
	}
	return &snapshotBackend{PublicationBackend: backend, directory: directory}, nil
}
