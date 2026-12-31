package queryserv

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// ReadArchivedPathsAtIndex restores paths from a recorded SQLite archive without starting a query session.
func ReadArchivedPathsAtIndex(ctx context.Context, databasePath string, scope graph_store.PathArchiveScope, ids []string) ([]toolscontract.ArchivedPathResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	archive, err := graph_sqlite.NewPathArchive(databasePath, graph_sqlite.DefaultPathArchiveLimits())
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(databasePath); err != nil {
		return nil, err
	}
	return readArchivedPaths(ctx, archive, scope, ids)
}

// ReleaseArchivedPathHolds commits a terminal owner's release without opening a graph session.
// An absent index has no remaining archive at the recorded location.
func ReleaseArchivedPathHolds(ctx context.Context, databasePath, owner string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(owner) == "" {
		return graph_store.ErrArchiveInput
	}
	archive, err := graph_sqlite.NewPathArchive(databasePath, graph_sqlite.DefaultPathArchiveLimits())
	if err != nil {
		return err
	}
	if _, err := os.Stat(databasePath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return archive.ReleasePathHolds(ctx, owner)
}

// OpenReadOnlySession owns a single SQLite handle and uses the standard read-lease path.
func OpenReadOnlySession(root, databasePath string) (*Session, error) {
	store, err := graph_sqlite.OpenReadOnly(databasePath)
	if err != nil {
		return nil, err
	}
	archive, err := graph_sqlite.NewPathArchive(databasePath, graph_sqlite.DefaultPathArchiveLimits())
	if err != nil {
		return nil, errors.Join(err, store.Close())
	}
	session, err := NewSession(SessionConfig{Root: root, Source: store, Closer: store, PathArchive: archive})
	if err != nil {
		return nil, errors.Join(err, store.Close())
	}
	return session, nil
}
