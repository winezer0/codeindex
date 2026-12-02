package indexer_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestDynamicTargetEvidenceSurvivesIndexing rejects name-only targets on both graph backends.
// This core target-identity gate also runs in short mode.
func TestDynamicTargetEvidenceSurvivesIndexing(t *testing.T) {
	for _, fixture := range []struct {
		name, file, source, target string
	}{
		{"php callback argument", "callback.php", `<?php function unrelated($a, $b) {} function invoke($fn) { call_user_func($fn, 'unrelated'); }`, ""},
		{"php string alias", "callback.php", `<?php function run() {} function invoke() { $fn = 'run'; $fn(); }`, "run"},
		{"php unknown string", "callback.php", `<?php function run() {} function invoke($fn) { $fn(); }`, ""},
		{"rust alias", "alias.rs", `fn callback_fn() {} fn run() {} fn invoke() { let callback_fn = run; callback_fn(); }`, "run"},
		{"rust ordinary alias", "alias.rs", `fn other() {} fn run() {} fn invoke() { let other = run; other(); }`, "run"},
		{"rust unknown alias", "alias.rs", `fn callback_fn() {} fn invoke() { let callback_fn = unknown; callback_fn(); }`, ""},
		{"rust mutable alias", "alias.rs", `fn callback_fn() {} fn run() {} fn replacement() {} fn invoke() { let mut callback_fn = run; callback_fn = replacement; callback_fn(); }`, ""},
	} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.name+"/"+backend, func(t *testing.T) {
				store, reopen := indexDynamicSourceFixture(t, backend, fixture.file, fixture.source)
				checkDynamicTargetEvidence(t, store, fixture.target)
				checkDynamicTargetEvidence(t, reopen(), fixture.target)
			})
		}
	}
}

// indexDynamicSourceFixture owns the shared parser-to-storage lifecycle for source-evidence gates.
func indexDynamicSourceFixture(t *testing.T, backend, file, source string) (graph_store.Store, func() graph_store.Store) {
	t.Helper()
	return indexDynamicFixtureFiles(t, backend, map[string]string{file: source})
}

// indexDynamicFixtureFiles owns the same publication lifecycle for single- and cross-file evidence gates.
func indexDynamicFixtureFiles(t *testing.T, backend string, files map[string]string) (graph_store.Store, func() graph_store.Store) {
	t.Helper()
	store, reopen := callableParameterStore(t, backend)
	options := pipeline.FullValueFlowOptions()
	cfg := DefaultConfig()
	cfg.ParserOptions = options
	registry := tsmgr.NewRegistry()
	require.NoError(t, registry.RegisterAllWithOptions(options))
	t.Cleanup(func() { require.NoError(t, registry.Close()) })
	idx, err := indexer.New(store, registry, cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	fixture := NewRepoFixture()
	for file, source := range files {
		fixture.AddFile(file, source)
	}
	root := fixture.Write(t)
	indexed, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, indexed.FailedFiles)
	return store, func() graph_store.Store {
		require.NoError(t, idx.Close())
		return reopen()
	}
}

// TestSourceReflectionEvidenceSurvivesIndexing preserves ordinary source calls through publication and reopen.
// This core dispatch-identity gate also runs in short mode.
func TestSourceReflectionEvidenceSurvivesIndexing(t *testing.T) {
	for _, fixture := range []struct{ file, method string }{
		{"go/source.go", "Call"}, {"java/Fake.java", "invoke"},
		{"csharp/Fake.cs", "Invoke"}, {"kotlin/source.kt", "invoke"},
		{"rust/source.rs", "call"},
		{"php/source.php", "call_user_func"},
	} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(fixture.file+"/"+backend, func(t *testing.T) {
				source, err := os.ReadFile(otherFixturePath("dynamic-call-evidence/reflection/" + fixture.file))
				require.NoError(t, err)
				store, reopen := indexDynamicSourceFixture(t, backend, filepath.Base(fixture.file), string(source))
				checkSourceReflectionEvidence(t, store, fixture.method)
				checkSourceReflectionEvidence(t, reopen(), fixture.method)
			})
		}
	}
}

// checkSourceReflectionEvidence rejects speculative reinterpretation while retaining the actual source call.
func checkSourceReflectionEvidence(t *testing.T, store graph_store.Store, method string) {
	t.Helper()
	found := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		require.Empty(t, dynamicdispatch.FactFromEdge(edge).Mechanism, "%s", edge.To)
		found = found || basetypes.ToNodeFromID(edge.To).SymbolName() == method
	}
	require.True(t, found)
}

func checkDynamicTargetEvidence(t *testing.T, store graph_store.Store, expected string) {
	t.Helper()
	calls := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind != basetypes.EdgeCalls || basetypes.ToNodeFromID(edge.From).Name != "invoke" {
			continue
		}
		calls++
		if expected != "" {
			require.Equal(t, expected, basetypes.ToNodeFromID(edge.To).Name)
			require.True(t, basetypes.IsResolvedTarget(edge.To))
			continue
		}
		require.True(t, basetypes.IsUnresolvedTarget(edge.To), "%s", edge.To)
		candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
		require.NoError(t, err)
		require.Empty(t, candidates)
	}
	require.Equal(t, 1, calls)
}
