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

// PolicySpec describes exclusion behavior without binding it to a repository root.
// Its zero value uses the standard built-in and .gitignore exclusions. To disable
// one of those sources explicitly, start from DefaultPolicySpec and override it.
type PolicySpec struct {
	Patterns         []string
	ExcludeTests     bool
	UseBuiltinDirs   bool
	UseBuiltinFiles  bool
	RespectGitignore bool
	initialized      bool
}

// DefaultPolicySpec returns the default indexing exclusion behavior.
func DefaultPolicySpec() PolicySpec {
	return PolicySpec{
		UseBuiltinDirs:   true,
		UseBuiltinFiles:  true,
		RespectGitignore: true,
		initialized:      true,
	}
}

// Build creates a repository-scoped policy from the root-independent specification.
func (spec PolicySpec) Build(root string, excludedRelRoots []string) (*Policy, error) {
	if !spec.initialized {
		defaults := DefaultPolicySpec()
		spec.UseBuiltinDirs = defaults.UseBuiltinDirs
		spec.UseBuiltinFiles = defaults.UseBuiltinFiles
		spec.RespectGitignore = defaults.RespectGitignore
	}
	return NewPolicy(PolicyOptions{
		Root:             root,
		Patterns:         spec.Patterns,
		ExcludedRelRoots: excludedRelRoots,
		ExcludeTests:     spec.ExcludeTests,
		UseBuiltinDirs:   spec.UseBuiltinDirs,
		UseBuiltinFiles:  spec.UseBuiltinFiles,
		RespectGitignore: spec.RespectGitignore,
	})
}

// Policy provides one exclusion entry point for a repository.
type Policy struct {
	root             string
	patternRules     *gitignore.RuleSet
	gitignoreMatcher *gitignore.RepositoryMatcher
	excludedRoots    []string
	excludeTests     bool
	useBuiltin       bool
}

// Root returns the repository root bound to the policy.
func (p *Policy) Root() string {
	if p == nil {
		return ""
	}
	return p.root
}

// MatchReason identifies the configured source that excluded a path.
type MatchReason string

const (
	MatchReasonNone      MatchReason = ""
	MatchReasonBuiltin   MatchReason = "excluded_builtin"
	MatchReasonUserRule  MatchReason = "excluded_user_rule"
	MatchReasonGitignore MatchReason = "excluded_gitignore"
	MatchReasonTest      MatchReason = "excluded_test"
)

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
		excludeTests:     options.ExcludeTests,
		useBuiltin:       options.UseBuiltinDirs || options.UseBuiltinFiles,
	}, nil
}

// Match reports whether a repository path is excluded by any configured source.
func (p *Policy) Match(absPath string, isDir bool) (bool, error) {
	excluded, _, err := p.MatchWithReason(absPath, isDir)
	return excluded, err
}

// MatchWithReason reports whether a path is excluded and the applicable policy source.
func (p *Policy) MatchWithReason(absPath string, isDir bool) (bool, MatchReason, error) {
	if p == nil {
		return false, MatchReasonNone, nil
	}
	rel, err := p.relativePath(absPath)
	if err != nil {
		return false, MatchReasonNone, err
	}
	if matchesExcludedRoot(rel, p.excludedRoots) {
		return true, MatchReasonUserRule, nil
	}
	if ignored, _ := p.patternRules.MatchesPathHow(rel, isDir); ignored {
		return true, p.matchReason(rel, isDir), nil
	}
	if p.gitignoreMatcher == nil {
		return false, MatchReasonNone, nil
	}
	ignored, err := p.gitignoreMatcher.Matches(absPath, isDir)
	if err != nil || !ignored {
		return ignored, MatchReasonNone, err
	}
	return true, MatchReasonGitignore, nil
}

// matchReason returns the highest-priority configured in-memory rule source.
func (p *Policy) matchReason(rel string, isDir bool) MatchReason {
	if p.excludeTests && rulesMatch(TestPatterns, rel, isDir) {
		return MatchReasonTest
	}
	if p.useBuiltin && rulesMatch(BuiltinPatterns(), rel, isDir) {
		return MatchReasonBuiltin
	}
	return MatchReasonUserRule
}

// rulesMatch checks one policy source without changing the policy decision.
func rulesMatch(patterns []string, rel string, isDir bool) bool {
	rules, err := compilePolicyRules(patterns)
	if err != nil {
		return false
	}
	matched, _ := rules.MatchesPathHow(rel, isDir)
	return matched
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
	return deduplicatePatterns(combined)
}

// deduplicatePatterns keeps the last occurrence so rule precedence remains stable.
func deduplicatePatterns(patterns []string) []string {
	seen := make(map[string]struct{}, len(patterns))
	result := make([]string, 0, len(patterns))
	for index := len(patterns) - 1; index >= 0; index-- {
		pattern := pathkey.Normalize(patterns[index])
		if _, exists := seen[pattern]; exists {
			continue
		}
		seen[pattern] = struct{}{}
		result = append(result, patterns[index])
	}
	for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
		result[left], result[right] = result[right], result[left]
	}
	return result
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
