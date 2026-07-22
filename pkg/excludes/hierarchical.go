package excludes

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Hierarchical matches paths by walking the chain from the repository root to the path's parent directory,
// checking ignore files at each level. Unlike .gitignore handling that only reads the repository root,
// ignore files in any directory are recognized, with patterns anchored to the directory containing the
// file — patterns in <root>/sub/.gortexignore only constrain paths under <root>/sub.
//
// Each directory's ignore file is read and compiled once on first request, then cached.
// So a full-index walk pays the read cost exactly once per directory regardless of tree depth.
// Hierarchical is safe for concurrent use.
type Hierarchical struct {
	root      string
	filenames []string

	mu    sync.RWMutex
	cache map[string]*Matcher // abs dir -> compiled matcher; nil value = directory has no ignore files
}

// NewHierarchical builds a directory-level ignore matcher rooted at root.
// filenames are the base names of ignore files recognized in each directory (e.g. ".gortexignore").
// An empty filename list produces a matcher that excludes nothing.
func NewHierarchical(root string, filenames ...string) *Hierarchical {
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return &Hierarchical{
		root:      filepath.Clean(root),
		filenames: filenames,
		cache:     make(map[string]*Matcher),
	}
}

// Match reports whether an absolute path is excluded by ignore files in any ancestor directory
// between the root and the path's parent. When isDir is true, the path is treated as a directory,
// so trailing-slash patterns prune the entire subtree. Paths outside the root are never excluded.
func (h *Hierarchical) Match(absPath string, isDir bool) bool {
	if h == nil || len(h.filenames) == 0 {
		return false
	}
	absPath = filepath.Clean(absPath)
	rel, err := filepath.Rel(h.root, absPath)
	if err != nil {
		return false
	}
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == "" || rel == ".." || strings.HasPrefix(rel, "../") {
		return false
	}

	// Test the path against the root's ignore matcher and each ancestor directory of the path itself
	// (excluding the path's own directory). Any level that excludes the path wins; a file's own
	// directory cannot exclude the file itself.
	dir := h.root
	if h.dirMatcher(dir).MatchAbsDir(absPath, dir, isDir) {
		return true
	}
	segs := strings.Split(rel, "/")
	for _, seg := range segs[:len(segs)-1] {
		dir = filepath.Join(dir, seg)
		if h.dirMatcher(dir).MatchAbsDir(absPath, dir, isDir) {
			return true
		}
	}
	return false
}

// dirMatcher returns a compiled ignore matcher for a directory, reading and parsing its ignore
// file on first request. A directory with no ignore files (or only empty files) caches a nil
// matcher; *Matcher methods are nil-safe, so callers need not check for nil.
func (h *Hierarchical) dirMatcher(dir string) *Matcher {
	h.mu.RLock()
	m, ok := h.cache[dir]
	h.mu.RUnlock()
	if ok {
		return m
	}

	var patterns []string
	for _, name := range h.filenames {
		patterns = append(patterns, readIgnoreFile(filepath.Join(dir, name))...)
	}
	if len(patterns) > 0 {
		m = NewMatcher(patterns)
	}

	h.mu.Lock()
	h.cache[dir] = m
	h.mu.Unlock()
	return m
}

// readIgnoreFile reads an ignore file and returns its non-empty, non-comment lines as
// gitignore-syntax patterns. A missing or unreadable file returns nil — recognizing ignore
// files is a convenience, not a hard requirement, so missing files or permission denials
// silently no-op.
func readIgnoreFile(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()

	var patterns []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns
}
