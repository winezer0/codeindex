package adapter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPublicationRejectsUndrainedSidecars preserves staged and published data on either publication path.
func TestPublicationRejectsUndrainedSidecars(t *testing.T) {
	for _, publish := range []struct {
		name string
		run  func(string, string) error
	}{{"replace", replaceAtomically}, {"create", publishMissing}} {
		for _, owner := range []string{"staged", "target", "orphan"} {
			for _, suffix := range []string{"-wal", "-journal"} {
				t.Run(publish.name+"/"+owner+suffix, func(t *testing.T) {
					root := t.TempDir()
					staged, target := filepath.Join(root, "staged"), filepath.Join(root, "target")
					files := map[string]string{staged: "new"}
					if owner != "orphan" {
						files[target] = "old"
					}
					sidecar := target + suffix
					if owner == "staged" {
						sidecar = staged + suffix
					}
					files[sidecar] = "uncheckpointed facts"
					for path, content := range files {
						require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
					}
					require.Error(t, publish.run(staged, target))
					for path, content := range files {
						data, err := os.ReadFile(path)
						require.NoError(t, err)
						require.Equal(t, content, string(data))
					}
					if owner == "orphan" {
						_, err := os.Stat(target)
						require.ErrorIs(t, err, os.ErrNotExist)
					}
				})
			}
		}
	}
}
