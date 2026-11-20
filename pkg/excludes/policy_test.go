package excludes

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/pkg/pathkey"
)

// TestPolicyMatch verifies all policy exclusion sources through one entry point.
func TestPolicyMatch(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(
		t,
		filepath.Join(root, ".gitignore"),
		"*.generated.go\nnested/*.secret.go\n!custom/data.go\n",
	)
	policy, err := NewPolicy(PolicyOptions{
		Root:             root,
		Patterns:         []string{"custom/**", "caf\u00e9/"},
		ExcludedRelRoots: []string{"vendor-local"},
		ExcludeTests:     true,
		UseBuiltinDirs:   true,
		UseBuiltinFiles:  true,
		RespectGitignore: true,
	})
	if err != nil {
		t.Fatalf("NewPolicy() error = %v", err)
	}
	tests := []struct {
		name  string
		path  string
		isDir bool
		want  bool
	}{
		{name: "builtin directory", path: ".cache", isDir: true, want: true},
		{name: "builtin file", path: "mcp.json", want: true},
		{name: "caller pattern remains terminal", path: "custom/data.go", want: true},
		{name: "unicode normalized caller pattern", path: "cafe\u0301/data.go", want: true},
		{name: "excluded root", path: "vendor-local/pkg/file.go", want: true},
		{name: "root gitignore", path: "code.generated.go", want: true},
		{name: "nested gitignore pattern", path: "nested/key.secret.go", want: true},
		{name: "test pattern", path: "service_test.go", want: true},
		{name: "included source", path: "service.go", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, matchErr := policy.Match(filepath.Join(root, filepath.FromSlash(test.path)), test.isDir)
			if matchErr != nil {
				t.Fatalf("Match() error = %v", matchErr)
			}
			if got != test.want {
				t.Fatalf("Match() = %v, want %v", got, test.want)
			}
		})
	}
}

// TestPolicyMatchOutsideRoot verifies that paths outside the repository are rejected.
func TestPolicyMatchOutsideRoot(t *testing.T) {
	root := t.TempDir()
	policy, err := NewPolicy(PolicyOptions{Root: root})
	if err != nil {
		t.Fatalf("NewPolicy() error = %v", err)
	}
	outside := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-outside", "file.go")
	if _, err := policy.Match(outside, false); err == nil {
		t.Fatal("Match() error = nil, want outside-root error")
	}
}

func TestPolicyPatternsDeduplicateKeepingLastRule(t *testing.T) {
	got := policyPatterns(PolicyOptions{Patterns: []string{"custom/", "other/", "custom/"}})
	count := 0
	last := -1
	for index, pattern := range got {
		if pathkey.Normalize(pattern) == "custom/" {
			count++
			last = index
		}
	}
	if count != 1 || last != len(got)-1 {
		t.Fatalf("custom rule occurrences/order = %d at %d in %v", count, last, got)
	}
}

// TestPolicySourceSwitches verifies each exclusion source can be disabled independently.
func TestPolicySourceSwitches(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, filepath.Join(root, ".gitignore"), "ignored.go\n")
	tests := []struct {
		name    string
		options PolicyOptions
		path    string
		isDir   bool
	}{
		{
			name: "builtin directories disabled",
			options: PolicyOptions{
				Root: root,
			},
			path: ".cache", isDir: true,
		},
		{
			name: "builtin files disabled",
			options: PolicyOptions{
				Root: root,
			},
			path: "mcp.json",
		},
		{
			name: "gitignore disabled",
			options: PolicyOptions{
				Root: root,
			},
			path: "ignored.go",
		},
		{
			name: "tests included",
			options: PolicyOptions{
				Root: root, ExcludeTests: false,
			},
			path: "service_test.go",
		},
		{
			name: "hidden path not implicitly excluded",
			options: PolicyOptions{
				Root: root, RespectGitignore: true,
			},
			path: ".custom/file.go",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy, err := NewPolicy(test.options)
			if err != nil {
				t.Fatalf("NewPolicy() error = %v", err)
			}
			matched, err := policy.Match(
				filepath.Join(root, filepath.FromSlash(test.path)),
				test.isDir,
			)
			if err != nil {
				t.Fatalf("Match() error = %v", err)
			}
			if matched {
				t.Fatalf("Match() = true, want false")
			}
		})
	}
}
func TestPolicySpecBuildBindsRepositoryRoot(t *testing.T) {
	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	writePolicyFile(t, filepath.Join(firstRoot, ".gitignore"), "first.go\n")
	writePolicyFile(t, filepath.Join(secondRoot, ".gitignore"), "second.go\n")
	spec := DefaultPolicySpec()
	first, err := spec.Build(firstRoot, nil)
	if err != nil {
		t.Fatalf("Build(firstRoot) error = %v", err)
	}
	second, err := spec.Build(secondRoot, nil)
	if err != nil {
		t.Fatalf("Build(secondRoot) error = %v", err)
	}
	if first.Root() != firstRoot || second.Root() != secondRoot {
		t.Fatalf("policy roots = (%q, %q), want (%q, %q)", first.Root(), second.Root(), firstRoot, secondRoot)
	}
	firstIgnored, err := first.Match(filepath.Join(firstRoot, "first.go"), false)
	if err != nil || !firstIgnored {
		t.Fatalf("first policy Match() = (%v, %v), want (true, nil)", firstIgnored, err)
	}
	secondIgnored, err := second.Match(filepath.Join(secondRoot, "second.go"), false)
	if err != nil || !secondIgnored {
		t.Fatalf("second policy Match() = (%v, %v), want (true, nil)", secondIgnored, err)
	}
	wrongRootIgnored, err := first.Match(filepath.Join(secondRoot, "first.go"), false)
	if err == nil || wrongRootIgnored {
		t.Fatalf("cross-root Match() = (%v, %v), want (false, error)", wrongRootIgnored, err)
	}
}
func TestZeroPolicySpecUsesSafeDefaults(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, filepath.Join(root, ".gitignore"), "ignored.go\n")
	policy, err := (PolicySpec{Patterns: []string{"custom/"}}).Build(root, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, test := range []struct {
		name  string
		path  string
		isDir bool
	}{
		{name: "builtin directory", path: ".cache", isDir: true},
		{name: "gitignore file", path: "ignored.go"},
		{name: "custom pattern", path: "custom", isDir: true},
	} {
		matched, matchErr := policy.Match(filepath.Join(root, filepath.FromSlash(test.path)), test.isDir)
		if matchErr != nil || !matched {
			t.Fatalf("%s Match() = (%v, %v), want (true, nil)", test.name, matched, matchErr)
		}
	}
}
func TestPolicySpecCanDisableDefaultsExplicitly(t *testing.T) {
	root := t.TempDir()
	spec := DefaultPolicySpec()
	spec.UseBuiltinDirs = false
	spec.UseBuiltinFiles = false
	spec.RespectGitignore = false
	policy, err := spec.Build(root, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, test := range []struct {
		name  string
		path  string
		isDir bool
	}{
		{name: "builtin directory", path: ".cache", isDir: true},
		{name: "builtin file", path: "mcp.json"},
	} {
		matched, matchErr := policy.Match(filepath.Join(root, filepath.FromSlash(test.path)), test.isDir)
		if matchErr != nil || matched {
			t.Fatalf("%s Match() = (%v, %v), want (false, nil)", test.name, matched, matchErr)
		}
	}
}

// TestPolicyExplicitSourceEnable verifies explicit true values preserve matching.
func TestPolicyExplicitSourceEnable(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, filepath.Join(root, ".gitignore"), "ignored.go\n")
	policy, err := NewPolicy(PolicyOptions{
		Root: root, UseBuiltinDirs: true, UseBuiltinFiles: true,
		RespectGitignore: true, ExcludeTests: true,
	})
	if err != nil {
		t.Fatalf("NewPolicy() error = %v", err)
	}
	for _, path := range []string{".cache/file.go", "mcp.json", "ignored.go", "service_test.go"} {
		matched, matchErr := policy.Match(filepath.Join(root, filepath.FromSlash(path)), false)
		if matchErr != nil {
			t.Fatalf("Match(%q) error = %v", path, matchErr)
		}
		if !matched {
			t.Fatalf("Match(%q) = false, want true", path)
		}
	}
}

// writePolicyFile writes a hard-coded policy fixture.
func writePolicyFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

// TestPolicyRulesBuiltin verifies built-in rules through the shared gitignore engine.
func TestPolicyRulesBuiltin(t *testing.T) {
	t.Parallel()
	rules, err := compilePolicyRules(BuiltinPatterns())
	if err != nil {
		t.Fatalf("compilePolicyRules() error = %v", err)
	}
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "root git metadata", path: ".git/HEAD", want: true},
		{name: "nested git metadata", path: "pkg/.git/HEAD", want: true},
		{name: "node modules", path: "src/node_modules/foo/index.js", want: true},
		{name: "vendor", path: "vendor/lib/x.go", want: true},
		{name: "binary output", path: "bin/Debug/app.dll", want: true},
		{name: "object output", path: "obj/Debug/net8.0/App.g.cs", want: true},
		{name: "source file", path: "pkg/foo.go", want: false},
		{name: "readme", path: "README.md", want: false},
		{name: "temporary file", path: "tmp.tmp", want: true},
		{name: "swap file", path: "deep/nested/file.swp", want: true},
		{name: "extended swap file", path: ".Makefile.swpx", want: true},
		{name: "backup file", path: "backup~", want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, _ := rules.MatchesPathHow(test.path, false)
			if got != test.want {
				t.Fatalf("MatchesPathHow(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}

// TestPolicyRulesNegation verifies ordered policy negation with explicit parent inclusion.
func TestPolicyRulesNegation(t *testing.T) {
	t.Parallel()
	rules, err := compilePolicyRules([]string{
		"dist/*",
		"!dist/keep/",
		"!dist/keep/**",
	})
	if err != nil {
		t.Fatalf("compilePolicyRules() error = %v", err)
	}
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "excluded child", path: "dist/junk.txt", want: true},
		{name: "included child", path: "dist/keep/foo.txt", want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, _ := rules.MatchesPathHow(test.path, false)
			if got != test.want {
				t.Fatalf("MatchesPathHow(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}

// TestPolicyRulesCommentsAndEmpty verifies inert policy lines are accepted.
func TestPolicyRulesCommentsAndEmpty(t *testing.T) {
	t.Parallel()
	rules, err := compilePolicyRules([]string{"", "# comment", "foo/"})
	if err != nil {
		t.Fatalf("compilePolicyRules() error = %v", err)
	}
	tests := []struct {
		name  string
		path  string
		isDir bool
		want  bool
	}{
		{name: "configured directory", path: "foo", isDir: true, want: true},
		{name: "unmatched directory", path: "bar", isDir: true, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, _ := rules.MatchesPathHow(test.path, test.isDir)
			if got != test.want {
				t.Fatalf("MatchesPathHow(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}
