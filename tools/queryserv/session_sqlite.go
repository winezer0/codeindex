package queryserv

import (
	"errors"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
)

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
