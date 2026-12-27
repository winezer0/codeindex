package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
)

// TestCLIExclusionParity checks CLI scanning and both public indexing entries.
func TestCLIExclusionParity(t *testing.T) {
	root, err := testfixture.Path("others/test-exclusion")
	require.NoError(t, err)
	for _, include := range []bool{false, true} {
		name := "excluded"
		want := []string{"keep.go"}
		if include {
			name, want = "included", append(want, "keep_test.go")
		}
		t.Run(name, func(t *testing.T) {
			flags := []string{"--repo", root, "--out-file", filepath.Join(t.TempDir(), "index.json"), "--workers", "1", "--progress", "off", "--log-format", "off"}
			if include {
				flags = append(flags, "--include-test-files")
			}
			args, err := parseFlags(flags)
			require.NoError(t, err)
			require.NoError(t, runIndex(t.Context(), args))
			data, err := os.ReadFile(args.outFile)
			require.NoError(t, err)
			var output indexOutput
			require.NoError(t, json.Unmarshal(data, &output))
			var paths []string
			for _, node := range output.Nodes {
				if node.Kind == string(basetypes.KindFile) {
					paths = append(paths, node.FilePath)
				}
			}
			sort.Strings(paths)
			require.Equal(t, want, paths)
			for _, entry := range []string{"context", "precontext"} {
				t.Run(entry, func(t *testing.T) { checkExclusionEntry(t, root, args, entry, want) })
			}
		})
	}
}

// TestSQLiteExclusionIncremental keeps publication consistent with the memory entry.
func TestSQLiteExclusionIncremental(t *testing.T) {
	root, err := testfixture.Path("others/test-exclusion")
	require.NoError(t, err)
	for _, include := range []bool{false, true} {
		name := "excluded"
		want := []string{"keep.go"}
		if include {
			name, want = "included", append(want, "keep_test.go")
		}
		t.Run(name, func(t *testing.T) {
			store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			cfg := buildConfig(cliArgs{workers: 1, includeTestFiles: include}, &precontext.Context{})
			idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			_, err = idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"keep.go", "keep_test.go"})
			require.NoError(t, err)
			var paths []string
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				if node.Kind == basetypes.KindFile {
					paths = append(paths, node.FilePath)
				}
			}
			sort.Strings(paths)
			require.Equal(t, want, paths)
		})
	}
}

// checkExclusionEntry verifies full and incremental file identities through one entry.
func checkExclusionEntry(t *testing.T, root string, args cliArgs, entry string, want []string) {
	t.Helper()
	store := graph_memory.New()
	cfg := buildConfig(args, &precontext.Context{})
	idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	if entry == "context" {
		_, err = idx.IndexCtx(t.Context(), root)
	} else {
		spec := cfg.ExclusionSpec()
		pc := precontext.Scan(precontext.ScanInput{RootPath: root, Exclusions: &spec})
		_, err = idx.IndexPrecontext(t.Context(), pc)
	}
	require.NoError(t, err)
	for _, incremental := range []bool{false, true} {
		if incremental {
			_, err = idx.ReindexFilesContext(t.Context(), root, []string{"keep.go", "keep_test.go"})
			require.NoError(t, err)
		}
		var paths []string
		for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
			if node.Kind == basetypes.KindFile {
				paths = append(paths, node.FilePath)
			}
		}
		sort.Strings(paths)
		require.Equal(t, want, paths)
	}
}
