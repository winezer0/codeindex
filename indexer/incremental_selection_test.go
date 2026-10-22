package indexer

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
)

// TestIndexableAffectedPaths covers deterministic selection and path rejection.
func TestIndexableAffectedPaths(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name     string
		affected []string
		files    []sourcewalk.WalkedFile
		want     []string
		invalid  bool
	}{
		{"empty", nil, nil, []string{}, false},
		{"excluded", []string{"keep_test.go"}, []sourcewalk.WalkedFile{{Path: filepath.Join(root, "keep.go")}}, []string{}, false},
		{"sorted", []string{"b.go", "a.go"}, []sourcewalk.WalkedFile{{Path: filepath.Join(root, "b.go")}, {Path: filepath.Join(root, "a.go")}}, []string{"a.go", "b.go"}, false},
		{"outside", nil, []sourcewalk.WalkedFile{{Path: filepath.Join(root, "..", "outside.go")}}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := indexableAffectedPaths(root, tc.affected, tc.files)
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
