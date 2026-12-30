package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSystemAuditAcrossProjectsAndIncremental preserves calls in projects declaring different environments.
// This deterministic storage regression is a correctness gate even in short mode.
func TestSystemAuditAcrossProjectsAndIncremental(t *testing.T) {
	root, err := testfixture.Path("others/system-call-governance/projects")
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "projects.sqlite")
	store, err := graph_sqlite.Open(path)
	require.NoError(t, err)
	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis = false, false, false
	cfg.MaxWorkers = 1
	idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
	require.NoError(t, err)
	_, err = idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	assertProjects := func() {
		service, err := queryserv.NewService(store)
		require.NoError(t, err)
		for _, symbol := range []string{"governLegacyPrefix", "governModernPrefix"} {
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: symbol, Depth: 1})
			require.NoError(t, err)
			require.Empty(t, result.Boundaries)
			require.Len(t, result.Nodes, 1)
			require.Equal(t, "removeprefix", result.Nodes[0].Name)
			require.Equal(t, `{"since":"3.9"}`, result.Nodes[0].Meta[basetypes.MetaCallableAvailability])
		}
	}
	assertProjects()
	_, err = idx.ReindexFilesContext(t.Context(), root, []string{"legacy/service.py", "modern/service.py"})
	require.NoError(t, err)
	assertProjects()
	require.NoError(t, idx.Close())
	require.NoError(t, store.Close())
	store, err = graph_sqlite.Open(path)
	require.NoError(t, err)
	defer store.Close()
	assertProjects()
}

// TestSystemEnvironmentRebuildAndReopen checks fresh memory graphs and persistent contract replacement.
func TestSystemEnvironmentRebuildAndReopen(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, language := range []string{"python", "c"} {
			t.Run(backend+"/"+language, func(t *testing.T) {
				root, err := testfixture.Path("others/system-call-governance/" + language)
				require.NoError(t, err)
				var store graph_store.ContextGraphWriter = graph_memory.New()
				path := filepath.Join(t.TempDir(), "system.sqlite")
				if backend == "sqlite" {
					store, err = graph_sqlite.Open(path)
					require.NoError(t, err)
				}
				versions := []basetypes.SystemEnvironment{{Version: "3.10"}, {Version: "3.8"}, {Version: "3.10"}, {}}
				symbol := "governPrefix"
				if language == "c" {
					versions = []basetypes.SystemEnvironment{{Platform: "windows"}, {Platform: "linux"}, {Platform: "windows"}, {}}
					symbol = "governProcess"
				}
				assertCall := func(want bool) {
					service, err := queryserv.NewService(store)
					require.NoError(t, err)
					result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: symbol, Depth: 1})
					require.NoError(t, err)
					if want {
						require.Len(t, result.Nodes, 1)
						require.Empty(t, result.Boundaries)
						condition := `{"since":"3.9"}`
						if language == "c" {
							condition = `{"platforms":["windows"]}`
						}
						require.Equal(t, condition, result.Nodes[0].Meta[basetypes.MetaCallableAvailability])
					} else {
						require.Empty(t, result.Nodes)
						require.Len(t, result.Boundaries, 1)
					}
				}
				for step, env := range versions {
					// The memory store has no repository contract ledger; each independent index owns a fresh graph.
					if backend == "memory" {
						store = graph_memory.New()
					}
					cfg := indexer.DefaultConfig()
					cfg.CrashIsolation, cfg.EnableSemanticPhase, cfg.EnableGoAnalysis = false, false, false
					cfg.EnableStdlibCallableFallback = true
					cfg.MaxWorkers = 1
					cfg.SystemEnvironments = map[string]basetypes.SystemEnvironment{language: env}
					idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
					require.NoError(t, err)
					// Mutation of the caller's map must not alter the indexer's frozen configuration.
					cfg.SystemEnvironments[language] = basetypes.SystemEnvironment{}
					indexed, err := idx.IndexCtx(t.Context(), root)
					require.NoError(t, err)
					require.Empty(t, indexed.FailedFiles)
					if backend == "sqlite" && step > 0 {
						require.True(t, indexed.ContextContractRebuilt)
					}
					assertCall(true)
					require.NoError(t, idx.Close())
					if backend == "sqlite" {
						require.NoError(t, store.(interface{ Close() error }).Close())
						store, err = graph_sqlite.Open(path)
						require.NoError(t, err)
						assertCall(true)
					}
				}
				if backend == "sqlite" {
					require.NoError(t, store.(interface{ Close() error }).Close())
				}
			})
		}
	}
}

// TestSystemEnvironmentConfigRejectsAmbiguousFacts validates configuration before parsing begins.
func TestSystemEnvironmentConfigRejectsAmbiguousFacts(t *testing.T) {
	for _, envs := range []map[string]basetypes.SystemEnvironment{
		{"": {Version: "3.10"}}, {"python": {Version: ">=3.9"}}, {"c": {Platform: "host"}},
	} {
		cfg := indexer.DefaultConfig()
		cfg.CrashIsolation = false
		cfg.SystemEnvironments = envs
		_, err := indexer.New(graph_memory.New(), indexer.NewRegistry(), cfg, nil)
		require.Error(t, err)
	}
}
