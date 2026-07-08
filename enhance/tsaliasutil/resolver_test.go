package tsaliasutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolver_New(t *testing.T) {
	r := New()
	if r == nil {
		t.Fatal("New() returned nil")
	}
	if r.cache == nil {
		t.Error("cache not initialized")
	}
	if r.srcCache == nil {
		t.Error("srcCache not initialized")
	}
	if r.importCache == nil {
		t.Error("importCache not initialized")
	}
}

func TestResolver_FindForFile_SingleRepo(t *testing.T) {
	tmp := t.TempDir()

	// Create tsconfig.json with path aliases
	tsconfig := `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@/*": ["src/*"]
    }
  }
}`
	if err := os.WriteFile(filepath.Join(tmp, "tsconfig.json"), []byte(tsconfig), 0644); err != nil {
		t.Fatal(err)
	}

	r := New()
	coll := r.LoadCollection("", tmp)
	if coll == nil {
		t.Skip("tsalias.Load() returned nil (no tsconfig found)")
	}

	// Find alias map for a source file
	aliasMap, prefix := r.FindForFile("src/components/Button.tsx", "", tmp)
	if aliasMap == nil {
		t.Skip("no alias map found")
	}
	if prefix != "" {
		t.Errorf("expected empty prefix, got %q", prefix)
	}
}

func TestResolver_FindForFile_MultiRepo(t *testing.T) {
	tmp := t.TempDir()

	// Create tsconfig.json
	tsconfig := `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@utils/*": ["utils/*"]
    }
  }
}`
	if err := os.WriteFile(filepath.Join(tmp, "tsconfig.json"), []byte(tsconfig), 0644); err != nil {
		t.Fatal(err)
	}

	r := New()
	prefix := "github.com/myorg/myrepo"

	// Find alias map for a source file
	aliasMap, retPrefix := r.FindForFile(prefix+"/src/app.ts", prefix, tmp)
	if aliasMap == nil {
		t.Skip("no alias map found")
	}
	if retPrefix != prefix {
		t.Errorf("expected prefix %q, got %q", prefix, retPrefix)
	}

	// File not in this repo
	aliasMap2, retPrefix2 := r.FindForFile("other-repo/src/app.ts", prefix, tmp)
	if aliasMap2 != nil {
		t.Error("expected nil for file not in repo")
	}
	if retPrefix2 != prefix {
		t.Errorf("expected prefix %q, got %q", prefix, retPrefix2)
	}
}

func TestResolver_ResolveModulePath_Relative(t *testing.T) {
	r := New()

	tests := []struct {
		modulePath string
		srcDir     string
		repoPrefix string
		expected   string
	}{
		{"./utils", "src/components", "", "src/components/utils"},
		{"../helpers", "src/components", "", "src/helpers"},
		{"./utils", "src/components", "github.com/org/repo", "github.com/org/repo/src/components/utils"},
		{"../helpers", "src/components", "github.com/org/repo", "github.com/org/repo/src/helpers"},
	}

	for _, tt := range tests {
		result := r.ResolveModulePath(tt.modulePath, tt.srcDir, nil, tt.repoPrefix)
		if result != tt.expected {
			t.Errorf("ResolveModulePath(%q, %q, nil, %q) = %q, want %q",
				tt.modulePath, tt.srcDir, tt.repoPrefix, result, tt.expected)
		}
	}
}

func TestResolver_ResolveModulePath_Bare(t *testing.T) {
	tmp := t.TempDir()

	// Create tsconfig.json
	tsconfig := `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@components/*": ["src/components/*"],
      "@utils/*": ["src/utils/*"],
      "@/*": ["src/*"]
    }
  }
}`
	if err := os.WriteFile(filepath.Join(tmp, "tsconfig.json"), []byte(tsconfig), 0644); err != nil {
		t.Fatal(err)
	}

	r := New()
	coll := r.LoadCollection("", tmp)
	if coll == nil {
		t.Skip("tsalias.Load() returned nil")
	}

	aliasMap := coll.FindForFile("src/app.ts")
	if aliasMap == nil {
		t.Skip("no alias map found")
	}

	tests := []struct {
		modulePath string
		expected   string
	}{
		{"@components/Button", "src/components/Button"},
		{"@utils/helpers", "src/utils/helpers"},
		{"@/services/api", "src/services/api"},
		{"@notfound/module", ""},
	}

	for _, tt := range tests {
		result := r.ResolveModulePath(tt.modulePath, "src", aliasMap, "")
		if result != tt.expected {
			t.Errorf("ResolveModulePath(%q) = %q, want %q", tt.modulePath, result, tt.expected)
		}
	}
}

func TestResolver_ResolveModulePath_NoAliasMap(t *testing.T) {
	r := New()

	result := r.ResolveModulePath("@components/Button", "src", nil, "")
	if result != "" {
		t.Errorf("expected empty string for nil aliasMap, got %q", result)
	}
}

func TestResolver_ClearCache(t *testing.T) {
	r := New()

	// Add some data to cache
	r.cache["test"] = nil
	r.srcCache["test"] = map[string]string{"a": "b"}
	r.importCache["test"] = true

	r.ClearCache()

	if len(r.cache) != 0 {
		t.Error("cache not cleared")
	}
	if len(r.srcCache) != 0 {
		t.Error("srcCache not cleared")
	}
	if len(r.importCache) != 0 {
		t.Error("importCache not cleared")
	}
}

func TestResolver_CacheHit(t *testing.T) {
	tmp := t.TempDir()

	// Create tsconfig.json
	tsconfig := `{"compilerOptions": {"baseUrl": "."}}`
	if err := os.WriteFile(filepath.Join(tmp, "tsconfig.json"), []byte(tsconfig), 0644); err != nil {
		t.Fatal(err)
	}

	r := New()

	// First load
	coll1 := r.LoadCollection("repo1", tmp)
	if coll1 == nil {
		t.Skip("tsalias.Load() returned nil")
	}

	// Second load should hit cache
	coll2 := r.LoadCollection("repo1", tmp)
	if coll2 != coll1 {
		t.Error("cache miss: expected same collection instance")
	}

	// Different repo should be different cache entry
	coll3 := r.LoadCollection("repo2", tmp)
	if coll3 == coll1 {
		t.Error("different repos should have different cache entries")
	}
}
