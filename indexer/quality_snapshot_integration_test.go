//go:build goanalysis_integration

package indexer_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/callpath"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/qualitybaseline"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/semantic/goanalysis"
)

// TestGoCallQualitySnapshot emits reproducible quality records and checks backend parity.
func TestGoCallQualitySnapshot(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Go semantic quality snapshot in short mode")
	}
	fixture := crossFileFixturePath(t)
	fixtureVersion := goFixtureVersion(t, fixture)
	codeVersion := goCodeVersion(t)
	platform := runtime.Version() + "/" + runtime.GOOS + "/" + runtime.GOARCH
	parity := make(map[qualitybaseline.AnalysisMode]qualitybaseline.Snapshot)
	for _, mode := range []qualitybaseline.AnalysisMode{qualitybaseline.SemanticDisabled, qualitybaseline.SemanticEnabled} {
		for _, backend := range []string{"memory", "sqlite"} {
			t.Run(string(mode)+"/"+backend, func(t *testing.T) {
				store, _ := callableParameterStore(t, backend)
				config := DefaultConfig()
				config.EnableSemanticPhase = false
				instance, err := indexer.New(store, indexer.NewRegistryWithOptions(config.ParserOptions), config, nil)
				require.NoError(t, err)
				defer func() { require.NoError(t, instance.Close()) }()
				indexed, err := instance.IndexCtx(t.Context(), fixture)
				require.NoError(t, err)
				require.Empty(t, indexed.FailedFiles, "index diagnostics: %+v", indexed.Errors)
				if mode == qualitybaseline.SemanticEnabled {
					scoped, scopeErr := instance.ScopedGraph()
					require.NoError(t, scopeErr)
					provider := goanalysis.NewProvider(false, nil)
					_, err = provider.Enrich(t.Context(), scoped, fixture)
					require.NoError(t, err)
					require.NoError(t, provider.Close())
				}
				snapshot := buildGoCallQualitySnapshot(t, store, fixture, mode, backend, codeVersion, fixtureVersion, platform)
				encoded, err := json.Marshal(snapshot)
				require.NoError(t, err)
				t.Logf("CALL_QUALITY_SNAPSHOT=%s", encoded)
				if previous, exists := parity[mode]; exists {
					require.Equal(t, previous.Expected, snapshot.Expected)
					require.Equal(t, previous.Observed, snapshot.Observed)
					require.Equal(t, previous.Metrics, snapshot.Metrics)
					require.Equal(t, previous.Candidates, snapshot.Candidates)
					require.Equal(t, previous.QueryStats, snapshot.QueryStats)
				} else {
					parity[mode] = snapshot
				}
			})
		}
	}
	require.Equal(t, 1.0, parity[qualitybaseline.SemanticDisabled].Metrics.Confirmed.Precision)
	require.GreaterOrEqual(t, parity[qualitybaseline.SemanticDisabled].Metrics.Confirmed.Recall, 6.0/7.0,
		"semantic-disabled confirmed relation recall must not regress below the recorded baseline")
	require.Equal(t, 1.0, parity[qualitybaseline.SemanticDisabled].Metrics.SourceSink.Recall)
	require.Equal(t, 1.0, parity[qualitybaseline.SemanticEnabled].Metrics.Confirmed.Precision)
	require.Equal(t, 1.0, parity[qualitybaseline.SemanticEnabled].Metrics.Confirmed.Recall)
	require.Equal(t, 1.0, parity[qualitybaseline.SemanticEnabled].Metrics.SourceSink.Recall)
}

func buildGoCallQualitySnapshot(t *testing.T, graph graph_store.Store, fixture string, mode qualitybaseline.AnalysisMode, backend, codeVersion, fixtureVersion, platform string) qualitybaseline.Snapshot {
	t.Helper()
	runner := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.Runner")
	otherRunner := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.OtherRunner")
	runWithInterface := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunWithInterface")
	runPair := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunPair")
	runWithOther := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunWithOtherInterface")
	runWithConcrete := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.RunWithConcrete")
	shellRun := graph_testutil.NodeByQualName(t, t.Context(), graph, "services.ShellRunner.Run")
	runnerMethod := interfaceMethod(t, graph, runner.ID, "Run")
	otherMethod := interfaceMethod(t, graph, otherRunner.ID, "Run")
	command := findNode(graph, basetypes.KindFunction, "Command", "os/exec")
	execRun := graph_testutil.NodeByQualName(t, t.Context(), graph, "os/exec.Cmd.Run")
	require.NotNil(t, command)
	require.NotNil(t, execRun)

	sourcePath := runWithInterface.FilePath
	source, err := os.ReadFile(filepath.Join(fixture, filepath.FromSlash(sourcePath)))
	require.NoError(t, err)
	locations := goCallLocations(string(source), map[string]int{"r.Run(value)": 3, "r.Run(ctx)": 1, "ShellRunner{}.Run(value)": 1, "exec.Command(": 1})
	require.Len(t, locations["r.Run(value)"], 3)
	require.Len(t, locations["r.Run(ctx)"], 1)
	require.Len(t, locations["ShellRunner{}.Run(value)"], 1)
	require.Len(t, locations["exec.Command("], 1)
	expected := qualitybaseline.Expectations{ConfirmedRelations: []string{
		callRelationIdentity(runWithInterface.ID, runnerMethod, sourcePath, locations["r.Run(value)"][0]),
		callRelationIdentity(runPair.ID, runnerMethod, sourcePath, locations["r.Run(value)"][1]),
		callRelationIdentity(runPair.ID, runnerMethod, sourcePath, locations["r.Run(value)"][2]),
		callRelationIdentity(runWithOther.ID, otherMethod, sourcePath, locations["r.Run(ctx)"][0]),
		callRelationIdentity(runWithConcrete.ID, shellRun.ID, sourcePath, locations["ShellRunner{}.Run(value)"][0]),
		callRelationIdentity(shellRun.ID, command.ID, sourcePath, locations["exec.Command("][0]),
		callRelationIdentity(shellRun.ID, execRun.ID, sourcePath, locations["exec.Command("][0]),
	}}
	sort.Strings(expected.ConfirmedRelations)

	callers := map[string]bool{runWithInterface.ID: true, runPair.ID: true, runWithOther.ID: true, runWithConcrete.ID: true, shellRun.ID: true}
	var observed qualitybaseline.Observation
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && callers[edge.From] && !basetypes.IsUnresolvedTarget(edge.To) {
			observed.ConfirmedRelations = append(observed.ConfirmedRelations, callRelationIdentity(edge.From, edge.To, edge.SourceFile, goCallLocation{line: edge.Line, column: edge.SourceCol}))
		}
	}
	sort.Strings(observed.ConfirmedRelations)

	policy := querypolicy.Policy{AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeMethodDispatchTo}, IncludeMethodDispatch: true}
	engine, err := querycompose.NewEngine(t.Context(), graph)
	require.NoError(t, err)
	result, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{Starts: []string{runWithInterface.ID}, Targets: []string{command.ID}, Direction: querypolicy.DirectionBidirectional, Policy: policy})
	require.NoError(t, err)
	pathResult := callpath.Enhance(result, command.ID, policy)
	expectedPath := stableNodePath([]string{runWithInterface.ID, runnerMethod, shellRun.ID, command.ID})
	for _, path := range pathResult.Paths {
		observed.SourceSinkPaths = append(observed.SourceSinkPaths, stableNodePath(path.Nodes))
	}
	sort.Strings(observed.SourceSinkPaths)
	expected.SourceSinkPaths = []string{expectedPath}
	metrics := qualitybaseline.Evaluate(mode, expected, observed)
	return qualitybaseline.Snapshot{
		SchemaVersion: 1, CodeVersion: codeVersion, FixtureVersion: fixtureVersion, Platform: platform,
		Backend: backend, SemanticMode: mode, AnalysisContract: analysiscontract.ContractSnapshot(),
		Expected: expected, Observed: observed, Metrics: metrics,
		Candidates: qualitybaseline.SummarizeCandidates(pathResult), QueryStats: result.Stats,
	}
}

type goCallLocation struct {
	line   int
	column int
}

// goCallLocations finds requested call occurrences and records their source coordinates.
func goCallLocations(source string, counts map[string]int) map[string][]goCallLocation {
	result := make(map[string][]goCallLocation, len(counts))
	for text, wanted := range counts {
		for start := 0; start < len(source) && len(result[text]) < wanted; {
			relative := strings.Index(source[start:], text)
			if relative < 0 {
				break
			}
			offset := start + relative
			line := strings.Count(source[:offset], "\n") + 1
			lastNewline := strings.LastIndex(source[:offset], "\n")
			result[text] = append(result[text], goCallLocation{line: line, column: offset - lastNewline})
			start = offset + len(text)
		}
	}
	return result
}

// callRelationIdentity builds one stable identity for a call relation occurrence.
func callRelationIdentity(from, to, sourceFile string, location goCallLocation) string {
	return strings.Join([]string{from, to, string(basetypes.EdgeCalls), filepath.ToSlash(sourceFile), strconv.Itoa(location.line), strconv.Itoa(location.column)}, "\x00")
}

// stableNodePath encodes a traversal path without depending on enumeration order.
func stableNodePath(nodes []string) string {
	return "nodes:" + strings.Join(nodes, "\x00")
}

// goFixtureVersion fingerprints fixture paths and their Go source contents.
func goFixtureVersion(t *testing.T, root string) string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".go") {
			paths = append(paths, path)
		}
		return nil
	})
	require.NoError(t, err)
	sort.Strings(paths)
	digest := sha256.New()
	for _, path := range paths {
		content, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		_, _ = digest.Write([]byte(filepath.ToSlash(strings.TrimPrefix(path, root))))
		_, _ = digest.Write([]byte{0})
		_, _ = digest.Write(content)
		_, _ = digest.Write([]byte{0})
	}
	return hex.EncodeToString(digest.Sum(nil))
}

// goCodeVersion reports module commits and fingerprints every dirty worktree.
func goCodeVersion(t *testing.T) string {
	t.Helper()
	workspaceRoot, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	var parts []string
	for _, module := range []string{"parser", "semantic", "codeindex"} {
		moduleRoot := filepath.Join(workspaceRoot, module)
		output, gitErr := exec.Command("git", "-C", moduleRoot, "rev-parse", "--short=12", "HEAD").Output()
		require.NoError(t, gitErr)
		status, statusErr := exec.Command("git", "-C", moduleRoot, "status", "--porcelain", "--untracked-files=all").Output()
		require.NoError(t, statusErr)
		revision := strings.TrimSpace(string(output))
		if len(status) > 0 {
			revision += "+worktree:" + goWorktreeFingerprint(t, moduleRoot)
		}
		parts = append(parts, module+"@"+revision)
	}
	return strings.Join(parts, ",")
}

// goWorktreeFingerprint distinguishes tracked changes and untracked source files from the module commit.
func goWorktreeFingerprint(t *testing.T, moduleRoot string) string {
	t.Helper()
	diff, err := exec.Command("git", "-C", moduleRoot, "diff", "--binary", "HEAD").Output()
	require.NoError(t, err)
	digest := sha256.New()
	_, _ = digest.Write(diff)
	untracked, err := exec.Command("git", "-C", moduleRoot, "ls-files", "--others", "--exclude-standard").Output()
	require.NoError(t, err)
	paths := strings.TrimSpace(string(untracked))
	if paths != "" {
		items := strings.Split(paths, "\n")
		sort.Strings(items)
		for _, path := range items {
			content, readErr := os.ReadFile(filepath.Join(moduleRoot, filepath.FromSlash(path)))
			require.NoError(t, readErr)
			_, _ = digest.Write([]byte(filepath.ToSlash(path)))
			_, _ = digest.Write([]byte{0})
			_, _ = digest.Write(content)
			_, _ = digest.Write([]byte{0})
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}
