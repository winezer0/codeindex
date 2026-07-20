package tsalias

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_FindsTsconfigAtRoot(t *testing.T) {
	dir := t.TempDir()
	cfg := `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@/*": ["src/*"],
      "@app": ["src/app/index.ts"]
    }
  }
}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(cfg), 0644))

	coll := Load(dir)
	require.NotNil(t, coll)
	require.Len(t, coll.Maps(), 1)

	m := coll.FindForFile("src/components/Button.tsx")
	require.NotNil(t, m)
	assert.Equal(t, ".", m.BaseURL)
	entry := findAliasEntry(m, "@/")
	require.NotNil(t, entry)
	assert.Equal(t, "src/", entry.TargetPrefix)
}

func TestLoad_NestedTsconfigWinsForChildren(t *testing.T) {
	dir := t.TempDir()
	rootCfg := `{"compilerOptions":{"paths":{"@/*":["root/*"]}}}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tsconfig.json"), []byte(rootCfg), 0644))

	nestedDir := filepath.Join(dir, "packages", "web")
	require.NoError(t, os.MkdirAll(nestedDir, 0755))
	nestedCfg := `{"compilerOptions":{"paths":{"@/*":["nested/*"]}}}`
	require.NoError(t, os.WriteFile(filepath.Join(nestedDir, "tsconfig.json"), []byte(nestedCfg), 0644))

	coll := Load(dir)
	require.NotNil(t, coll)

	m := coll.FindForFile("packages/web/src/App.tsx")
	require.NotNil(t, m)
	assert.Equal(t, "packages/web", m.DirPrefix)

	m = coll.FindForFile("apps/api/src/server.ts")
	require.NotNil(t, m)
	assert.Equal(t, "", m.DirPrefix)
}

func TestLoad_SkipsNodeModules(t *testing.T) {
	dir := t.TempDir()
	nm := filepath.Join(dir, "node_modules", "some-pkg")
	require.NoError(t, os.MkdirAll(nm, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(nm, "tsconfig.json"),
		[]byte(`{"compilerOptions":{"paths":{"@/*":["should/not/be/used/*"]}}}`), 0644))

	coll := Load(dir)
	if coll == nil {
		return
	}
	for _, m := range coll.Maps() {
		assert.NotContains(t, m.DirPrefix, "node_modules")
	}
}

func TestLoad_NoConfigsReturnsNil(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, Load(dir))
}

func TestLoad_MalformedConfigSkipped(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tsconfig.json"),
		[]byte(`{ this is not json`), 0644))
	assert.Nil(t, Load(dir))
}

func TestJSONCTolerantAliasContext(t *testing.T) {
	root := t.TempDir()
	cfg := `{
  // path aliases for the app
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      /* first target does not exist; second does */
      "@/*": ["nonexistent/*", "src/*"],
      "$config": ["src/config.ts"],
    },
  },
}`
	writeAliasFile(t, filepath.Join(root, "tsconfig.json"), cfg)

	col := Load(root)
	require.NotNil(t, col)
	m := col.FindForFile("app.ts")
	require.NotNil(t, m)
	require.Len(t, m.Entries, 2)
}

func TestStripJSONCPreservesStrings(t *testing.T) {
	in := []byte(`{"a": "http://x.y/* z", "b": "trailing,", /* c */ "d": 1,}`)
	out := string(stripJSONC(in))
	if !contains(out, `"http://x.y/* z"`) {
		t.Fatalf("string content was mangled: %s", out)
	}
	if !contains(out, `"trailing,"`) {
		t.Fatalf("comma inside string was stripped: %s", out)
	}
	if contains(out, "/* c */") {
		t.Fatalf("block comment survived: %s", out)
	}
}

func writeAliasFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func findAliasEntry(m *Map, aliasPrefix string) *Alias {
	for i := range m.Entries {
		if m.Entries[i].AliasPrefix == aliasPrefix {
			return &m.Entries[i]
		}
	}
	return nil
}
