package excludes

import (
	"path/filepath"
	"strings"
)

// vendorDirNames is the set of directory names that signify vendored dependencies or
// build outputs, derived from Builtin at init time. Wildcard entries (like "*.tmp")
// are discarded — they identify files, not directory subtrees.
var vendorDirNames = func() map[string]struct{} {
	m := make(map[string]struct{}, len(Builtin))
	for _, p := range Builtin {
		if !strings.HasSuffix(p, "/") {
			continue
		}
		name := strings.TrimSuffix(p, "/")
		if strings.ContainsAny(name, "*?!/") {
			continue
		}
		m[name] = struct{}{}
	}
	return m
}()

// IsVendored reports whether a path lies inside a vendored or build-output directory
// tracked by Builtin (vendor/, node_modules/, Pods/, target/, .venv/, ...). It lets
// callers outside the indexer (e.g. MCP contract tools) apply the same "not our code"
// judgment without rolling a new list.
//
// Accepts any of: repository-root-relative ("pkg/x.go"), repo-prefixed
// ("repo/pkg/x.go"), or absolute ("/abs/path/pkg/x.go"). Matching is per-path-segment
// because the caller may not know where the repository root is.
func IsVendored(path string) bool {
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
