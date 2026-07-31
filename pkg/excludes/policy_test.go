package excludes

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPolicyMatch verifies all policy exclusion sources through one entry point.
func TestPolicyMatch(t *testing.T) {
	root := t.TempDir()
	writePolicyFile(t, filepath.Join(root, ".gitignore"), "*.generated.go\nnested/*.secret.go\n")

	policy, err := NewPolicy(PolicyOptions{
		Root:             root,
		Patterns:         []string{"custom/**"},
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
		{name: "caller pattern", path: "custom/data.go", want: true},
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
