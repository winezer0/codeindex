package textsearch

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestDiscoverScopedPathsReplay checks that discovered inputs, diagnostics and matches share root-relative identity.
func TestDiscoverScopedPathsReplay(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"src/child/keep.go": "hit\n", "src/child/large.go": "hit hit hit\n",
		"src/children/other.go": "hit\n", "src/child/notes.txt": "hit\n", "src/node_modules/skip.go": "hit\n",
	} {
		absolute := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	plan := Plan{
		Root: root, Path: "src", Patterns: []Pattern{{ID: "p", Expression: "hit", AllowedPrefixes: []string{"./src/child/"}}},
		Policy: FilePolicy{Glob: "child/*.go", ExcludedDirs: []string{"node_modules"}},
		Budget: Budget{MaxFileBytes: 5}, Errors: ErrorPartial,
	}
	files, diagnostics, err := engine.Discover(t.Context(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(files, []SourceFile{{Path: "src/child/keep.go", Size: 4}}) {
		t.Fatalf("frozen files = %+v", files)
	}
	if len(diagnostics.Issues) != 1 || diagnostics.Issues[0].FilePath != "src/child/large.go" || diagnostics.Issues[0].Code != IssueFileTooLarge {
		t.Fatalf("diagnostics = %+v", diagnostics)
	}
	result, err := engine.Execute(t.Context(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || result.Matches[0].FilePath != files[0].Path || result.Matches[0].StartLine != 1 {
		t.Fatalf("matches = %+v", result.Matches)
	}
	plan.Files, plan.Path = files, ""
	replayed, err := engine.Execute(t.Context(), plan)
	if err != nil || !reflect.DeepEqual(replayed.Matches, result.Matches) {
		t.Fatalf("replayed = %+v, err=%v", replayed, err)
	}
	plan.Files, plan.Path, plan.Policy.Glob = nil, "src/child/keep.go", "*.go"
	result, err = engine.Execute(t.Context(), plan)
	if err != nil || len(result.Matches) != 1 || result.Matches[0].FilePath != "src/child/keep.go" {
		t.Fatalf("single-file result = %+v, err=%v", result, err)
	}
	plan.Path, plan.Policy.Glob = "src", "["
	if _, _, err = engine.Discover(t.Context(), plan); err == nil {
		t.Fatal("invalid glob accepted")
	}
	plan.Policy.Glob = ""
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err = engine.Discover(ctx, plan); err == nil {
		t.Fatal("canceled discovery accepted")
	}
	plan.Root = filepath.Join(root, "missing")
	if _, _, err = engine.Discover(t.Context(), plan); err == nil {
		t.Fatal("missing root accepted")
	}
	plan.Patterns = nil
	if _, _, err = engine.Discover(t.Context(), plan); err == nil {
		t.Fatal("invalid plan accepted")
	}
}

// TestDiscoverScopedBudgets preserves file and byte limits after changing the path basis.
func TestDiscoverScopedBudgets(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"a.go", "b.go"} {
		if err := os.WriteFile(filepath.Join(root, "src", file), []byte("hit\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	engine, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, reason string
		budget       Budget
	}{
		{"files", ReasonMaxFiles, Budget{MaxFiles: 1}},
		{"bytes", ReasonMaxTotalBytes, Budget{MaxTotalBytes: 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, diagnostics, err := engine.Discover(t.Context(), Plan{Root: root, Path: "src", Patterns: []Pattern{{ID: "p", Expression: "hit"}}, Budget: tc.budget})
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 || files[0].Path != "src/a.go" || !diagnostics.Truncated || !reflect.DeepEqual(diagnostics.Reasons, []string{tc.reason}) {
				t.Fatalf("files = %+v, diagnostics = %+v", files, diagnostics)
			}
		})
	}
}
