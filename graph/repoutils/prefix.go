package repoutils

import (
	"path/filepath"
	"strings"
)

// PrefixPath prepends a repository prefix to a file path (multi-repo mode only).
// It converts a relative path into the path key used by the graph store.
// When repoPrefix is empty, relPath is returned as-is (single-repo mode).
func PrefixPath(relPath, repoPrefix string) string {
	if repoPrefix == "" {
		return relPath
	}
	prefix := repoPrefix + "/"
	if strings.HasPrefix(relPath, prefix) {
		return relPath
	}
	return prefix + relPath
}

// StripPrefix removes the repository prefix from a prefixed path, returning the pure relative path.
// If the path has no prefix (single-repo mode), it is returned unchanged.
func StripPrefix(prefixedPath, repoPrefix string) string {
	if repoPrefix == "" {
		return prefixedPath
	}
	prefix := repoPrefix + "/"
	return strings.TrimPrefix(prefixedPath, prefix)
}

// RelKey converts an absolute file path into a key relative to absRoot.
// The returned key uses forward-slash separators and, in multi-repo mode,
// appends the repository prefix. It is used for file timestamp maps and
// as the path index for the Trigram searcher.
func RelKey(absPath, absRoot, repoPrefix string) string {
	rel, err := filepath.Rel(absRoot, absPath)
	if err != nil {
		rel = absPath
	}
	rel = filepath.ToSlash(rel)
	if repoPrefix != "" {
		return repoPrefix + "/" + rel
	}
	return rel
}
