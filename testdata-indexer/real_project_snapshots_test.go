package testdata_indexer_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
)

type realProjectSample struct {
	Language    string `json:"language"`
	Directory   string `json:"directory"`
	Commit      string `json:"commit"`
	LicenseFile string `json:"license_file"`
	Files       int    `json:"files"`
	SourceFiles int    `json:"source_files"`
	SHA256      string `json:"sha256"`
}

// TestRealProjectSnapshots verifies immutable upstream inputs before measuring resolver quality.
func TestRealProjectSnapshots(t *testing.T) {
	root := otherFixturePath("lexical-real-projects")
	raw, err := os.ReadFile(filepath.Join(root, "samples.json"))
	require.NoError(t, err)
	var manifest struct {
		Version int                 `json:"version"`
		Samples []realProjectSample `json:"samples"`
	}
	require.NoError(t, json.Unmarshal(raw, &manifest))
	require.Equal(t, 1, manifest.Version)
	var languages []string
	for _, sample := range manifest.Samples {
		languages = append(languages, sample.Language)
		t.Run(sample.Language, func(t *testing.T) {
			directory := filepath.Join(root, sample.Directory)
			require.Len(t, sample.Commit, 40)
			require.FileExists(t, filepath.Join(directory, filepath.FromSlash(sample.LicenseFile)))
			files, sources, digest := realProjectSnapshotDigest(t, directory)
			require.Equal(t, sample.Files, files)
			require.Equal(t, sample.SourceFiles, sources)
			require.Equal(t, sample.SHA256, digest, "upstream snapshot changed; do not silently update the baseline")
		})
	}
	require.Equal(t, []string{"java", "csharp", "rust", "php", "c", "cpp"}, languages)
}

// realProjectSnapshotDigest hashes exact file bytes and sorted relative paths, including license notices.
func realProjectSnapshotDigest(t *testing.T, root string) (int, int, string) {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(relative))
		return nil
	})
	require.NoError(t, err)
	sort.Strings(paths)
	hash := sha256.New()
	sources := 0
	for _, path := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		require.NoError(t, err)
		digest := sha256.Sum256(raw)
		_, err = fmt.Fprintf(hash, "%s\x00%x\n", path, digest)
		require.NoError(t, err)
		switch filepath.Ext(path) {
		case ".java", ".cs", ".rs", ".php", ".c", ".h", ".cpp", ".hpp":
			sources++
		}
	}
	return len(paths), sources, hex.EncodeToString(hash.Sum(nil))
}
