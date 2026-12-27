package indexer_test

import (
	"encoding/json"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

type bindingMatrixCase struct {
	name, symbol, file, origin string
	line                       int
	kind                       basetypes.NodeKind
	state                      basetypes.ResolutionState
	candidates                 []int
	builtin, excluded          bool
}

// bindingMatrixCases defines source identities and conservative resolution boundaries.
func bindingMatrixCases() []bindingMatrixCase {
	resolved, unresolved := basetypes.ResolutionResolved, basetypes.ResolutionUnresolved
	ast, fallback := basetypes.OriginASTResolved, basetypes.OriginASTInferredFallback
	cases := []bindingMatrixCase{
		{name: "go-grouped", symbol: "len", origin: basetypes.OriginTextMatched, state: unresolved, excluded: true},
		{name: "go-grouped-match", symbol: "len", file: "local.go", line: 3, origin: ast, state: resolved},
		{name: "go-local-before", symbol: "len", origin: ast, state: resolved, builtin: true},
		{name: "go-local-after", symbol: "closure@4", file: "caller.go", line: 4, kind: basetypes.KindClosure, origin: ast, state: resolved},
		{name: "go-import-alias", symbol: "len", origin: fallback, state: unresolved},
		{name: "kotlin-overload", symbol: "run", file: "Local.kt", line: 1, origin: ast, state: resolved},
		{name: "kotlin-ambiguous", symbol: "run", file: "Local.kt", origin: basetypes.OriginTextMatched, state: basetypes.ResolutionAmbiguous, candidates: []int{1, 2}},
		{name: "kotlin-default", symbol: "run", file: "Local.kt", line: 1, origin: ast, state: resolved},
		{name: "kotlin-lambda", symbol: "run", file: "Local.kt", line: 1, origin: ast, state: resolved},
		{name: "kotlin-extension", symbol: "run", file: "Caller.kt", origin: basetypes.OriginTextMatched, state: unresolved, candidates: []int{2}},
		{name: "python-source", symbol: "len", file: "caller.py", line: 1, origin: basetypes.OriginASTInferred, state: resolved},
	}
	for _, name := range []string{"parameter", "local-before"} {
		cases = append(cases, bindingMatrixCase{name: "python-" + name, symbol: "len", origin: fallback, state: unresolved})
	}
	cases = append(cases, bindingMatrixCase{name: "python-local-after", symbol: "closure@2", file: "caller.py", line: 2, kind: basetypes.KindClosure, origin: ast, state: resolved})
	cases = append(cases, bindingMatrixCase{name: "python-import", symbol: "measure", file: "local.py", line: 1, origin: ast, state: resolved})
	for _, language := range []struct{ name, extension string }{{"javascript", "js"}, {"typescript", "ts"}} {
		cases = append(cases, bindingMatrixCase{name: language.name + "-parameter", symbol: "parseInt", origin: fallback, state: unresolved})
		for _, local := range []struct {
			name string
			line int
		}{{"local-before", 3}, {"local-after", 2}, {"hoist", 3}} {
			if local.name == "local-before" {
				cases = append(cases, bindingMatrixCase{name: language.name + "-" + local.name, symbol: "parseInt", origin: fallback, state: unresolved})
				continue
			}
			if language.name == "javascript" && local.name == "local-after" {
				cases = append(cases, bindingMatrixCase{name: language.name + "-" + local.name, symbol: "closure@2", file: "caller.js", line: 2, kind: basetypes.KindClosure, origin: ast, state: resolved})
				continue
			}
			cases = append(cases, bindingMatrixCase{name: language.name + "-" + local.name, symbol: "parseInt", file: "caller." + language.extension, line: local.line, origin: basetypes.OriginASTInferred, state: basetypes.ResolutionUnspecified})
		}
		cases = append(cases, bindingMatrixCase{name: language.name + "-import", symbol: "measure", file: "local." + language.extension, line: 1, origin: ast, state: resolved})
	}
	return cases
}

// TestBindingMatrix keeps this core semantic gate enabled in short mode.
func TestBindingMatrix(t *testing.T) {
	for _, fixture := range bindingMatrixCases() {
		t.Run(fixture.name, func(t *testing.T) {
			var baseline string
			for _, backend := range []string{"memory", "sqlite"} {
				t.Run(backend, func(t *testing.T) {
					snapshot := runBindingMatrix(t, fixture, backend)
					if baseline == "" {
						baseline = snapshot
					}
					require.Equal(t, baseline, snapshot, "backends must preserve the same call evidence")
				})
			}
		})
	}
}

// runBindingMatrix compares full indexing with caller and declaration reindexing.
func runBindingMatrix(t *testing.T, fixture bindingMatrixCase, backend string) string {
	t.Helper()
	root, err := testfixture.Path("others/builtin-binding/" + fixture.name)
	require.NoError(t, err)
	store := bindingMatrixStore(t, backend)
	idx := bindingMatrixIndexer(t, store)
	result, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	before, callerFile := assertBindingMatrix(t, store, fixture)
	files := []string{callerFile}
	if fixture.file != "" && fixture.file != callerFile {
		files = append(files, fixture.file)
	}
	for _, file := range files {
		result, err := idx.ReindexFilesContext(t.Context(), root, []string{file})
		require.NoError(t, err)
		require.Empty(t, result.FailedFiles)
		after, _ := assertBindingMatrix(t, store, fixture)
		require.Equal(t, before, after, "reindexing %s must preserve authoritative evidence", file)
	}
	return before
}

// bindingMatrixStore creates an isolated graph backend for lifecycle comparisons.
func bindingMatrixStore(t *testing.T, backend string) graph_store.ContextGraphWriter {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New()
	}
	db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

// bindingMatrixIndexer shares deterministic parser-only configuration between index modes.
func bindingMatrixIndexer(t *testing.T, store graph_store.ContextGraphWriter) *indexer.Indexer {
	t.Helper()
	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation, cfg.EnableLSP, cfg.EnableSemanticPhase = false, false, false
	cfg.MaxWorkers = 1
	idx, err := indexer.New(store, indexer.NewRegistry(), cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	return idx
}

// assertBindingMatrix checks exact targets, candidate identities and one callsite edge.
func assertBindingMatrix(t *testing.T, store graph_store.ContextGraphWriter, fixture bindingMatrixCase) (string, string) {
	t.Helper()
	nodes := map[string]*basetypes.Node{}
	for _, node := range testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
	}
	var calls []*basetypes.Edge
	for _, edge := range testutil.AllEdges(t, t.Context(), store) {
		if caller := nodes[edge.From]; edge.Kind == basetypes.EdgeCalls && caller != nil && caller.Name == "Caller" {
			calls = append(calls, edge)
		}
	}
	wire, err := json.Marshal(calls)
	require.NoError(t, err)
	require.Len(t, calls, 1, "callsite must have exactly one authoritative edge: %s", wire)
	edge := calls[0]
	target := basetypes.ToNodeFromID(edge.To)
	require.Equal(t, fixture.symbol, target.Name)
	require.Equal(t, fixture.origin, edge.Origin)
	require.Equal(t, fixture.state, edge.ResolutionState)
	if fixture.builtin {
		require.Equal(t, basetypes.SystemLayerBuiltin, target.SystemLayer)
		require.True(t, target.IsResolved)
	} else {
		require.Equal(t, basetypes.SystemLayerNone, target.SystemLayer)
		require.Zero(t, edge.ResolutionEvidence&basetypes.EvidenceSystemCatalog)
	}
	if fixture.line > 0 {
		require.Equal(t, matrixSourceID(t, nodes, fixture, fixture.line), edge.To)
	} else if !fixture.builtin {
		require.True(t, basetypes.IsUnresolvedTarget(edge.To))
	}
	var candidates []string
	for _, line := range fixture.candidates {
		candidates = append(candidates, matrixSourceID(t, nodes, fixture, line))
	}
	actual := resolution.ExistingCandidateIDs(edge)
	require.ElementsMatch(t, candidates, actual)
	sort.Strings(actual)
	exclusions, err := basetypes.DecodeCandidateExclusions(edge.Meta[basetypes.MetaCandidateExclusions])
	require.NoError(t, err)
	if fixture.excluded {
		require.Equal(t, true, edge.Meta[basetypes.MetaBuiltinShadowed])
		require.Len(t, exclusions, 1)
		require.Equal(t, basetypes.CandidateExclusionArityConflict, exclusions[0].Reason)
		rejected := fixture
		rejected.file = "local.go"
		require.Equal(t, matrixSourceID(t, nodes, rejected, 3), exclusions[0].CandidateID)
	}
	snapshot, err := json.Marshal([]any{edge.From, edge.To, edge.SourceFile, edge.Line, edge.SourceCol, edge.ArgCount, edge.Origin, edge.ResolutionState, edge.ResolutionEvidence, actual, edge.Meta[basetypes.MetaCandidateEvidence], edge.Meta[basetypes.MetaBuiltinShadowed], exclusions})
	require.NoError(t, err)
	return string(snapshot), filepath.Base(nodes[edge.From].FilePath)
}

// matrixSourceID locates the complete canonical identity of a fixture declaration.
func matrixSourceID(t *testing.T, nodes map[string]*basetypes.Node, fixture bindingMatrixCase, line int) string {
	t.Helper()
	var ids []string
	for id, node := range nodes {
		if node.Name == fixture.symbol && filepath.Base(node.FilePath) == fixture.file && node.StartLine == line && (node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod || fixture.kind == basetypes.KindClosure && node.Kind == fixture.kind) {
			require.Equal(t, basetypes.SystemLayerNone, node.SystemLayer)
			ids = append(ids, id)
		}
	}
	require.Len(t, ids, 1, "source declaration %s:%d", fixture.file, line)
	return ids[0]
}
