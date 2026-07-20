package tsalias

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCache_FindForFile_SingleRepo(t *testing.T) {
	root := writeTsConfig(t, `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}}}`)
	cache := New()

	collection := cache.LoadCollection("", root)
	if collection == nil {
		t.Fatal("LoadCollection() returned nil")
	}
	aliasMap, prefix := cache.FindForFile("src/components/Button.tsx", "", root)
	if aliasMap == nil {
		t.Fatal("FindForFile() returned nil alias map")
	}
	if prefix != "" {
		t.Fatalf("prefix = %q, want empty", prefix)
	}
}

func TestCache_FindForFile_MultiRepo(t *testing.T) {
	root := writeTsConfig(t, `{"compilerOptions":{"baseUrl":".","paths":{"@utils/*":["utils/*"]}}}`)
	cache := New()
	repoPrefix := "github.com/myorg/myrepo"

	aliasMap, gotPrefix := cache.FindForFile(repoPrefix+"/src/app.ts", repoPrefix, root)
	if aliasMap == nil {
		t.Fatal("FindForFile() returned nil alias map")
	}
	if gotPrefix != repoPrefix {
		t.Fatalf("prefix = %q, want %q", gotPrefix, repoPrefix)
	}
	aliasMap, gotPrefix = cache.FindForFile("other-repo/src/app.ts", repoPrefix, root)
	if aliasMap != nil {
		t.Fatal("FindForFile() returned alias map for another repo")
	}
	if gotPrefix != repoPrefix {
		t.Fatalf("prefix = %q, want %q", gotPrefix, repoPrefix)
	}
}

func TestCache_CacheHitAndClear(t *testing.T) {
	root := writeTsConfig(t, `{"compilerOptions":{"baseUrl":"."}}`)
	cache := New()

	first := cache.LoadCollection("repo1", root)
	second := cache.LoadCollection("repo1", root)
	if first == nil || second != first {
		t.Fatal("LoadCollection() did not reuse cached collection")
	}
	cache.Clear()
	third := cache.LoadCollection("repo1", root)
	if third == nil || third == first {
		t.Fatal("Clear() did not reset cached collection")
	}
}

func writeTsConfig(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "tsconfig.json"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return root
}
