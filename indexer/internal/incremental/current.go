package incremental

import (
	"sort"

	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/scope"
)

// ChangedFiles compares persisted mtimes with a current repository walk and returns sorted relative paths.
func ChangedFiles(root string, stored map[string]int64, walked []sourcewalk.WalkedFile) ([]string, error) {
	current := make(map[string]int64, len(walked))
	for _, file := range walked {
		rel, err := scope.RepositoryFilePath(root, file.Path)
		if err != nil {
			return nil, err
		}
		current[rel] = file.MtimeNano
	}
	changed := make(map[string]struct{})
	for file, mtime := range current {
		if stored[file] != mtime {
			changed[file] = struct{}{}
		}
	}
	for file := range stored {
		if _, exists := current[file]; !exists {
			changed[file] = struct{}{}
		}
	}
	paths := make([]string, 0, len(changed))
	for file := range changed {
		paths = append(paths, file)
	}
	sort.Strings(paths)
	return paths, nil
}
