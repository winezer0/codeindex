package excludes

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/excludes/gitignore"
)

// PolicyOptions configures all repository exclusion sources.
type PolicyOptions struct {
	Root             string
	Patterns         []string
	ExcludedRelRoots []string
	ExcludeTests     bool
	// UseBuiltinDirs controls built-in directory exclusions.
	UseBuiltinDirs bool
	// UseBuiltinFiles controls built-in file exclusions.
	UseBuiltinFiles bool
	// RespectGitignore controls repository .gitignore matching.
	RespectGitignore bool
}

// Policy provides one exclusion entry point for a repository.
type Policy struct {
	root             string
	matcher          *Matcher
	gitignoreMatcher *gitignore.RepositoryMatcher
	excludedRoots    []string
}

// NewPolicy creates a repository-scoped exclusion policy.
func NewPolicy(options PolicyOptions) (*Policy, error) {
	root, err := filepath.Abs(options.Root)
	if err != nil {
		return nil, fmt.Errorf("resolve exclusion root: %w", err)
	}
	var repositoryMatcher *gitignore.RepositoryMatcher
	if options.RespectGitignore {
		repositoryMatcher, err = gitignore.NewRepositoryMatcher(root)
		if err != nil {
			return nil, fmt.Errorf("initialize gitignore matcher: %w", err)
		}
	}
	patterns := policyPatterns(options)
	return &Policy{
		root:             filepath.Clean(root),
		matcher:          NewMatcher(patterns),
		gitignoreMatcher: repositoryMatcher,
		excludedRoots:    normalizeExcludedRoots(options.ExcludedRelRoots),
	}, nil
}

// Match reports whether a repository path is excluded by any configured source.
func (p *Policy) Match(absPath string, isDir bool) (bool, error) {
	if p == nil {
		return false, nil
	}
	rel, err := p.relativePath(absPath)
	if err != nil {
		return false, err
	}
	if matchesExcludedRoot(rel, p.excludedRoots) {
		return true, nil
	}
	if p.matcher.MatchAbsDir(absPath, p.root, isDir) {
		return true, nil
	}
	if p.gitignoreMatcher == nil {
		return false, nil
	}
	return p.gitignoreMatcher.Matches(absPath)
}

// policyPatterns combines built-in, caller-provided, and optional test patterns.
func policyPatterns(options PolicyOptions) []string {
	capacity := len(options.Patterns)
	if options.UseBuiltinDirs {
		capacity += len(BuiltinDirs)
	}
	if options.UseBuiltinFiles {
		capacity += len(BuiltinFiles)
	}
	if options.ExcludeTests {
		capacity += len(TestPatterns)
	}
	combined := make([]string, 0, capacity)
	if options.UseBuiltinDirs {
		combined = append(combined, BuiltinDirs...)
	}
	if options.UseBuiltinFiles {
		combined = append(combined, BuiltinFiles...)
	}
	combined = append(combined, options.Patterns...)
	if options.ExcludeTests {
		combined = append(combined, TestPatterns...)
	}
	return combined
}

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

// relativePath resolves a path relative to the policy root and rejects outside paths.
func (p *Policy) relativePath(absPath string) (string, error) {
	rel, err := filepath.Rel(p.root, filepath.Clean(absPath))
	if err != nil {
		return "", fmt.Errorf("resolve exclusion path: %w", err)
	}
	rel = filepath.ToSlash(rel)
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("path %q is outside exclusion root %q", absPath, p.root)
	}
	return rel, nil
}
