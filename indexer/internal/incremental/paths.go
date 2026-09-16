package incremental

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/winezer0/codeindex/scope"
)

// NormalizeInvalidationPaths converts changed file names to sorted repository paths.
func NormalizeInvalidationPaths(root string, files []string) ([]string, error) {
	seen := make(map[string]struct{}, len(files))
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file == "" {
			continue
		}
		path := file
		if filepath.IsAbs(path) {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil, fmt.Errorf("relative invalidation path %q: %w", file, err)
			}
			path = rel
		}
		path, err := scope.NormalizeRepositoryPath(path)
		if err != nil {
			return nil, fmt.Errorf("normalize invalidation path %q: %w", file, err)
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}
