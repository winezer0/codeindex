package excludes

import (
	"path/filepath"
	"strings"

	ignore "github.com/sabhiram/go-gitignore"
	"github.com/winezer0/codeindex/pkg/pathkey"
)

// Matcher tests whether paths should be excluded from indexing/watching.
// Safe for concurrent reads once constructed.
type Matcher struct {
	ign      *ignore.GitIgnore
	patterns []string
}

// NewMatcher compiles the given pattern list into a Matcher. A nil/empty list is valid
// and matches nothing.
//
// Patterns are converted to Unicode NFC so that patterns naming non-ASCII directories
// match whatever Unicode form the filesystem walk produces — MatchRel also converts
// candidate paths to the same form before testing.
func NewMatcher(patterns []string) *Matcher {
	cleaned := make([]string, 0, len(patterns))
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		cleaned = append(cleaned, pathkey.Normalize(p))
	}
	return &Matcher{
		ign:      ignore.CompileIgnoreLines(cleaned...),
		patterns: cleaned,
	}
}

// Patterns returns the cleaned pattern list (empty lines and comments removed).
func (m *Matcher) Patterns() []string {
	if m == nil {
		return nil
	}
	out := make([]string, len(m.patterns))
	copy(out, m.patterns)
	return out
}

// MatchRel reports whether a repository-root-relative path is excluded.
// Path separators are normalized to forward slashes and the path is converted to Unicode
// NFC before matching — the same normalization NewMatcher applies to patterns — so
// non-ASCII path components compare correctly against their patterns regardless of whether
// the OS yields decomposed (macOS NFD) or precomposed (Linux / git NFC) forms.
func (m *Matcher) MatchRel(relPath string) bool {
	if m == nil || m.ign == nil {
		return false
	}
	rel := pathkey.Normalize(filepath.ToSlash(relPath))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "" || rel == "." {
		return false
	}
	return m.ign.MatchesPath(rel)
}

// MatchAbs reports whether an absolute path under root is excluded.
// Returns false if the path is not under root.
func (m *Matcher) MatchAbs(absPath, root string) bool {
	return m.MatchAbsDir(absPath, root, false)
}

// MatchAbsDir reports whether an absolute path under root is excluded.
// When isDir is true, the path is treated as a directory, so trailing-slash patterns
// (like "build/") match the directory itself — letting callers prune entire subtrees
// without walking and retesting each file. Returns false if the path is not under root.
func (m *Matcher) MatchAbsDir(absPath, root string, isDir bool) bool {
	if m == nil || m.ign == nil {
		return false
	}
	rel, err := filepath.Rel(root, absPath)
	if err != nil {
		return false
	}
	if isDir {
		rel += "/"
	}
	return m.MatchRel(rel)
}
