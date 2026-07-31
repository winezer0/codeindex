package excludes

import (
	"path/filepath"
	"strings"
)

// normalizeExcludedRoots normalizes repository-relative excluded directory roots.
func normalizeExcludedRoots(roots []string) []string {
	normalized := make([]string, 0, len(roots))
	for _, root := range roots {
		root = strings.Trim(filepath.ToSlash(filepath.Clean(root)), "/")
		if root != "" && root != "." && root != ".." && !strings.HasPrefix(root, "../") {
			normalized = append(normalized, root)
		}
	}
	return normalized
}

// matchesExcludedRoot reports whether a relative path belongs to an excluded root.
func matchesExcludedRoot(rel string, roots []string) bool {
	for _, root := range roots {
		if rel == root || strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}
