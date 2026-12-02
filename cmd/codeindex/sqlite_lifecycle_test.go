package main

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

// TestCLIProducesSealedSQLite exercises discovery, artifact creation, indexing, writer close and readonly reopening.
// This publication correctness gate remains enabled in short mode.
func TestCLIProducesSealedSQLite(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "vulndemo", "others", "flow-closure"))
	require.NoError(t, err)
	output := filepath.Join(t.TempDir(), "nested", "index.sqlite")
	require.NoError(t, runIndex(t.Context(), cliArgs{repoPath: root, format: formatSQLite, outFile: output, workers: 1}))
	require.NoError(t, indexprep.ValidateArtifactReady(t.Context(), output))
	require.NoError(t, indexprep.ValidateAnalysisContract(t.Context(), output))
	reader, err := graph_sqlite.OpenReadOnly(output)
	require.NoError(t, err)
	defer func() { require.NoError(t, reader.Close()) }()
	var functions []string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), reader) {
		if node.FilePath == "main.go" && node.Kind == basetypes.KindFunction {
			functions = append(functions, node.Name)
		}
	}
	sort.Strings(functions)
	require.Equal(t, []string{"Driver", "Sink", "Source", "Unrelated"}, functions)
}

// TestCLIStoreCreationFailures checks output validation before indexing can change a database.
func TestCLIStoreCreationFailures(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(file, []byte("original"), 0o600))
	directory := filepath.Join(root, "directory")
	require.NoError(t, os.Mkdir(directory, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "keep"), []byte("original"), 0o600))
	for _, args := range []cliArgs{
		{format: outputFormat("invalid")},
		{format: formatSQLite, outFile: filepath.Join(file, "index.sqlite")},
		{format: formatSQLite, outFile: directory},
	} {
		_, _, err := createStore(args)
		require.Error(t, err)
	}
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
	t.Chdir(root)
	_, store, err := createStore(cliArgs{format: formatSQLite})
	require.NoError(t, err)
	require.NoError(t, store.Seal(t.Context()))
	require.NoError(t, indexprep.ValidateArtifactReady(t.Context(), "codeindex.sqlite"))
}

// TestSQLiteOutputRejectsClosedAndNonPersistentStores avoids reporting publication success after a backend error.
func TestSQLiteOutputRejectsClosedAndNonPersistentStores(t *testing.T) {
	store, err := graph_sqlite.Open(":memory:")
	require.NoError(t, err)
	require.ErrorIs(t, outputSQLite(t.Context(), store, &indexer.IndexResult{}), graph_sqlite.ErrCheckpointUnsupported)
	require.ErrorIs(t, store.Close(), graph_sqlite.ErrCheckpointUnsupported)
	require.Error(t, outputSQLite(t.Context(), store, &indexer.IndexResult{}))
}

// TestCLIDiscoveryFailureNeverCreatesOutput covers cancellation and invalid source admission.
func TestCLIDiscoveryFailureNeverCreatesOutput(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		ctx  context.Context
		root string
	}{
		{ctx, root}, {t.Context(), filepath.Join(root, "missing")},
	} {
		output := filepath.Join(t.TempDir(), "index.sqlite")
		require.Error(t, runIndex(test.ctx, cliArgs{repoPath: test.root, format: formatSQLite, outFile: output, logFormat: "off"}))
		_, err := os.Stat(output)
		require.ErrorIs(t, err, os.ErrNotExist)
	}
}

// TestCLIAdmissionRejectsInvalidEndpoints checks source and log destinations before a writer is acquired.
func TestCLIAdmissionRejectsInvalidEndpoints(t *testing.T) {
	_, err := parseFlags(nil)
	require.Error(t, err)
	root := t.TempDir()
	file := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(file, []byte("original"), 0o600))
	for _, path := range []string{file, filepath.Join(root, "missing")} {
		_, err := parseFlags([]string{"--repo", path})
		require.Error(t, err)
	}
	require.Error(t, runIndex(t.Context(), cliArgs{repoPath: root, logFile: filepath.Join(file, "index.log")}))
}

// TestCLICanceledSQLiteIndexReleasesWriter verifies a fatal index error still closes its output backend.
func TestCLICanceledSQLiteIndexReleasesWriter(t *testing.T) {
	root, err := filepath.Abs("../../../vulndemo/others/flow-closure")
	require.NoError(t, err)
	repo := precontext.Scan(precontext.ScanInput{RootPath: root})
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	defer func() { require.NoError(t, registry.Close()) }()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	output := filepath.Join(t.TempDir(), "cancelled.sqlite")
	require.ErrorIs(t, runSingleRepo(ctx, repo, cliArgs{format: formatSQLite, outFile: output, workers: 1}, nil, registry), context.Canceled)
	require.NoError(t, os.Remove(output))
	require.Error(t, runSingleRepo(t.Context(), repo, cliArgs{format: outputFormat("invalid")}, nil, registry))
}
