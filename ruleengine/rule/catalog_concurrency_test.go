package rule

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/filelock"
)

// TestFileCatalogRecoversAbandonedLock permits writes after an unowned lock file remains.
func TestFileCatalogRecoversAbandonedLock(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, ".catalog.lock"), nil, 0600))
	catalog := NewFileCatalog(root)
	saved, err := catalog.Save(catalogTestRule("one", "one"), "")
	require.NoError(t, err)
	require.Equal(t, "one", saved.Rule.ID)
	require.NoError(t, catalog.Delete(saved.Rule.ID, saved.Revision))
}

// TestFileCatalogCoordinatesWriters verifies shared storage cannot silently lose revisions.
func TestFileCatalogCoordinatesWriters(t *testing.T) {
	root := t.TempDir()
	first, second := NewFileCatalog(root), NewFileCatalog(root)
	current := catalogTestRule("one", "one")
	saved, err := first.Save(current, "")
	require.NoError(t, err)
	lock, err := filelock.Acquire(filepath.Join(root, ".catalog.lock"))
	require.NoError(t, err)
	_, err = second.Save(current, saved.Revision)
	require.ErrorContains(t, err, "rule catalog is busy")
	require.NoError(t, lock.Close())
	current.Description = "updated"
	updated, err := first.Save(current, saved.Revision)
	require.NoError(t, err)
	_, err = second.Save(current, saved.Revision)
	require.EqualError(t, err, "rule revision conflict")
	require.EqualError(t, second.Delete(current.ID, saved.Revision), "rule revision conflict")
	require.NoError(t, second.Delete(current.ID, updated.Revision))
}

// TestFileCatalogRejectsInvalidRootAndSkipsUnknownFields distinguishes storage failures from bad rules.
func TestFileCatalogRejectsInvalidRootAndSkipsUnknownFields(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "plain.txt")
	require.NoError(t, os.WriteFile(path, nil, 0600))
	_, err := NewFileCatalog(path).Load()
	require.ErrorContains(t, err, "not a directory")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "any"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "any", "one.yaml"), []byte("rules: []\nmisspelled: true"), 0600))
	var logs bytes.Buffer
	loaded, err := NewFileCatalogWithLogger(root, slog.New(slog.NewTextHandler(&logs, nil))).Load()
	require.NoError(t, err)
	require.Empty(t, loaded.Rules)
	require.Contains(t, logs.String(), "field misspelled not found")
}
