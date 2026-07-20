package tsaliasresolve

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/precontext/tsalias"
)

func TestResolve_WildcardAlias(t *testing.T) {
	m := &tsalias.Map{
		Entries: []tsalias.Alias{
			{AliasPrefix: "@/", TargetPrefix: "src/", HasWildcard: true},
		},
	}
	assert.Equal(t, "src/lib/foo", Resolve(m, "@/lib/foo"))
}

func TestResolve_ExactAlias(t *testing.T) {
	m := &tsalias.Map{
		Entries: []tsalias.Alias{
			{AliasPrefix: "$utils", TargetPrefix: "src/util/index.ts"},
		},
	}
	assert.Equal(t, "src/util/index", Resolve(m, "$utils"))
	assert.Equal(t, "", Resolve(m, "$utils/format"))
}

func TestResolve_BaseURLPrepended(t *testing.T) {
	m := &tsalias.Map{
		BaseURL: "src",
		Entries: []tsalias.Alias{
			{AliasPrefix: "@/", TargetPrefix: "", HasWildcard: true},
		},
	}
	assert.Equal(t, "src/lib/foo", Resolve(m, "@/lib/foo"))
}

func TestResolve_LongestPrefixWins(t *testing.T) {
	m := &tsalias.Map{
		Entries: []tsalias.Alias{
			{AliasPrefix: "@components/", TargetPrefix: "src/components/", HasWildcard: true},
			{AliasPrefix: "@/", TargetPrefix: "src/", HasWildcard: true},
		},
	}
	assert.Equal(t, "src/components/Button", Resolve(m, "@components/Button"))
	assert.Equal(t, "src/Button", Resolve(m, "@/Button"))
}

func TestResolve_NoMatch(t *testing.T) {
	m := &tsalias.Map{
		Entries: []tsalias.Alias{
			{AliasPrefix: "@/", TargetPrefix: "src/", HasWildcard: true},
		},
	}
	assert.Equal(t, "", Resolve(m, "react"))
	assert.Equal(t, "", Resolve(nil, "@/foo"))
}

func TestResolve_LoadedContextUsesDiskGroundedTarget(t *testing.T) {
	root := t.TempDir()
	cfg := `{
  "compilerOptions": {
    "baseUrl": ".",
    "paths": {
      "@/*": ["nonexistent/*", "src/*"],
      "$config": ["src/config.ts"]
    }
  }
}`
	writeResolveFile(t, filepath.Join(root, "tsconfig.json"), cfg)
	writeResolveFile(t, filepath.Join(root, "src", "Button.ts"), "export const Button = 1;")
	writeResolveFile(t, filepath.Join(root, "src", "config.ts"), "export const c = 1;")

	col := tsalias.Load(root)
	require.NotNil(t, col)
	m := col.FindForFile("app.ts")
	require.NotNil(t, m)

	assert.Equal(t, "src/Button", Resolve(m, "@/Button"))
	assert.Equal(t, "src/config", Resolve(m, "$config"))
	assert.Equal(t, "", Resolve(m, "react"))
}

func writeResolveFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}
