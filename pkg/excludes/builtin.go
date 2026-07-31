// Package excludes provides a unified path exclusion matcher for the indexer's initial
// walk and the watcher's event filtering. Patterns follow .gitignore semantics (via
// go-gitignore): a leading '/' anchors to the root, a trailing '/' restricts to
// directories, '!' negates, and '**' matches any number of path segments.
package excludes

// BuiltinPatterns returns an isolated copy of unconditional exclusion patterns.
// TestPatterns are intentionally opt-in through PolicyOptions.ExcludeTests.
func BuiltinPatterns() []string {
	patterns := make([]string, 0, len(BuiltinDirs)+len(BuiltinFiles))
	patterns = append(patterns, BuiltinDirs...)
	patterns = append(patterns, BuiltinFiles...)
	return patterns
}
