// Package excludes provides a unified path exclusion matcher for the indexer's initial
// walk and the watcher's event filtering. Patterns follow .gitignore semantics (via
// go-gitignore): a leading '/' anchors to the root, a trailing '/' restricts to
// directories, '!' negates, and '**' matches any number of path segments.
package excludes

import (
	"path/filepath"
	"strings"
)

// BuiltinPatterns returns an isolated copy of unconditional exclusion patterns.
// TestPatterns are intentionally opt-in through PolicyOptions.ExcludeTests.
func BuiltinPatterns() []string {
	patterns := make([]string, 0, len(BuiltinDirs)+len(BuiltinFiles))
	patterns = append(patterns, BuiltinDirs...)
	patterns = append(patterns, BuiltinFiles...)
	return patterns
}

// IsIgnoredDir reports whether a path lies inside a vendored or build-output directory
// tracked by BuiltinDirs (vendor/, node_modules/, Pods/, target/, .venv/, ...). It lets
// callers outside the indexer (e.g. MCP contract tools) apply the same "not our code"
// judgment without rolling a new list.
//
// Accepts any of: repository-root-relative ("pkg/x.go"), repo-prefixed
// ("repo/pkg/x.go"), or absolute ("/abs/path/pkg/x.go"). Matching is per-path-segment
// because the caller may not know where the repository root is.
func IsIgnoredDir(path string) bool {
	// vendorDirNames is the set of directory names that signify vendored dependencies or
	// build outputs, derived from BuiltinDirs at init time.
	var vendorDirNames = func() map[string]struct{} {
		m := make(map[string]struct{}, len(BuiltinDirs))
		for _, p := range BuiltinDirs {
			name := strings.TrimSuffix(p, "/")
			if strings.ContainsAny(name, "*?!/") {
				continue
			}
			m[name] = struct{}{}
		}
		return m
	}()

	if path == "" {
		return false
	}
	p := filepath.ToSlash(path)
	for _, seg := range strings.Split(p, "/") {
		if _, ok := vendorDirNames[seg]; ok {
			return true
		}
	}
	return false
}
