package incremental

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
)

func TestChangedFilesIncludesModifiedAndDeletedPaths(t *testing.T) {
	paths, err := ChangedFiles("C:/repo", map[string]int64{
		"a.go": 1,
		"deleted.go": 2,
	}, []sourcewalk.WalkedFile{{Path: "C:/repo/a.go", MtimeNano: 3}, {Path: "C:/repo/new.go", MtimeNano: 4}})
	require.NoError(t, err)
	require.Equal(t, []string{"a.go", "deleted.go", "new.go"}, paths)
}
