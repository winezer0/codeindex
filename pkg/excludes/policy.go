package excludes

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/pathkey"
	gitignore "github.com/winezer0/goignore"
)

const policyRuleSource = "<exclusion-policy>"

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
	patternRules     *gitignore.RuleSet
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
		repositoryMatcher, err = gitignore.NewRepositoryMatcherWithConfig(
			root,
			gitignore.RepositoryConfig{
				Hidden:          true,
				IgnoreFileNames: []string{".gitignore"},
			},
		)
		if err != nil {
			return nil, fmt.Errorf("initialize gitignore matcher: %w", err)
		}
	}
	patternRules, err := compilePolicyRules(policyPatterns(options))
	if err != nil {
		return nil, fmt.Errorf("compile exclusion patterns: %w", err)
	}
	return &Policy{
		root:             filepath.Clean(root),
		patternRules:     patternRules,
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
	if ignored, _ := p.patternRules.MatchesPathHow(rel, isDir); ignored {
		return true, nil
	}
	if p.gitignoreMatcher == nil {
		return false, nil
	}
	return p.gitignoreMatcher.Matches(absPath, isDir)
}

// compilePolicyRules compiles normalized in-memory exclusion rules.
func compilePolicyRules(patterns []string) (*gitignore.RuleSet, error) {
	normalized := make([]string, len(patterns))
	for index, pattern := range patterns {
		normalized[index] = pathkey.Normalize(pattern)
	}
	return gitignore.CompileLines(policyRuleSource, normalized)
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
	return pathkey.Normalize(rel), nil
}
