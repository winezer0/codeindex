package indexer

import (
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/dataflow"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestReplayValueHashContracts protects exact input identities beyond JSON equivalence.
func TestReplayValueHashContracts(t *testing.T) {
	for _, test := range []struct {
		name        string
		left, right any
		equal       bool
	}{
		{"map order", map[string]any{"a": 1, "b": "two"}, map[string]any{"b": "two", "a": 1}, true},
		{"array order", []string{"a", "b"}, []string{"b", "a"}, false},
		{"numeric type", int(1), float64(1), false},
		{"invalid UTF8", string([]byte{0xff}), string([]byte{0xfe}), false},
		{"nil slice", []string(nil), []string{}, false},
		{"typed evidence", []string{"a"}, []any{"a"}, false},
		{"custom numeric encoding", big.NewInt(1), big.NewInt(2), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			left, err := replayValueHash(test.left)
			require.NoError(t, err)
			right, err := replayValueHash(test.right)
			require.NoError(t, err)
			require.Equal(t, test.equal, left == right)
		})
	}
	_, err := replayValueHash(make(chan int))
	require.Error(t, err)
	_, err = replayValueHash(map[int]string{1: "one"})
	require.Error(t, err)
	cycle := map[string]any{}
	cycle["self"] = cycle
	_, err = replayValueHash(cycle)
	require.ErrorContains(t, err, "nesting depth")
}

// replayUnitGraph provides isolated canonical graph facts without a source repository fixture.
func replayUnitGraph(t *testing.T) *graph_memory.Graph {
	t.Helper()
	graph := graph_memory.New()
	id, err := scope.BuildScopeID("replay-ws", "replay", ".")
	require.NoError(t, err)
	require.NoError(t, graph.RegisterScopeContext(t.Context(), scope.CodeScope{ScopeID: id, WorkspaceID: "replay-ws", RepoPrefix: "replay", ProjectID: "."}))
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "file.go", StartLine: 1, Language: basetypes.LanguageGo,
		ScopeID: id, WorkspaceID: "replay-ws", RepoPrefix: "replay", ProjectID: ".", Meta: map[string]any{"labels": []string{"original"}}}
	node.ID = (basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath, StartLine: node.StartLine, Language: node.Language, ScopeID: node.ScopeID, IsResolved: true}).ToNodeID()
	require.NoError(t, graph.AddNodeContext(t.Context(), node))
	return graph
}

// TestReplayGraphIdentity verifies isolated clones, complete metadata and source immutability.
func TestReplayGraphIdentity(t *testing.T) {
	source := replayUnitGraph(t)
	want, err := replayGraphHash(t.Context(), source)
	require.NoError(t, err)
	clone, err := source.CloneContext(t.Context())
	require.NoError(t, err)
	got, err := replayGraphHash(t.Context(), clone)
	require.NoError(t, err)
	require.Equal(t, want, got)
	nodes, err := graph_store.ReadAllNodesStrict(t.Context(), clone)
	require.NoError(t, err)
	node := graph_store.CloneNode(nodes[0])
	node.Meta["labels"].([]string)[0] = "changed"
	require.NoError(t, clone.AddNodeContext(t.Context(), node))
	changed, err := replayGraphHash(t.Context(), clone)
	require.NoError(t, err)
	require.NotEqual(t, want, changed)
	unchanged, err := replayGraphHash(t.Context(), source)
	require.NoError(t, err)
	require.Equal(t, want, unchanged)
}

// TestReplayMeasurementFailureAndEvidence keeps failure status and exclusive evidence writes observable.
func TestReplayMeasurementFailureAndEvidence(t *testing.T) {
	failure := errors.New("controlled replay failure")
	record, err := replayMeasure(replayMeasurementSpec{Stage: "unit"}, func() error { return failure })
	require.ErrorIs(t, err, failure)
	require.True(t, record.BoundaryGCOutsideTimer)
	require.False(t, record.Instrumented)
	var live []byte
	record, err = replayMeasure(replayMeasurementSpec{Stage: "unit"}, func() error { live = make([]byte, 65536); return nil })
	require.NoError(t, err)
	require.GreaterOrEqual(t, record.AllocatedBytes, uint64(65536))
	runtime.KeepAlive(live)
	output := t.TempDir()
	path := filepath.Join(output, "evidence.json")
	require.NoError(t, replayWriteJSON(path, record))
	require.ErrorIs(t, replayWriteJSON(path, record), os.ErrExist)
	_, err = replayMeasure(replayMeasurementSpec{Output: filepath.Join(output, "missing"), Stage: "unit", Profile: true}, func() error { t.Fatal("action after setup failure"); return nil })
	require.Error(t, err)
	record, err = replayMeasure(replayMeasurementSpec{Output: output, Stage: "unit-profile", Iteration: 1, Profile: true}, func() error { return nil })
	require.NoError(t, err)
	require.True(t, record.Instrumented)
	for _, suffix := range []string{"before.heap.pprof", "cpu.pprof", "after.heap.pprof"} {
		require.FileExists(t, filepath.Join(output, "unit-profile-1."+suffix))
	}
}

// TestReplayOutputBoundary preserves source bytes and permits only external output locations.
func TestReplayOutputBoundary(t *testing.T) {
	root := t.TempDir()
	require.Error(t, replayValidatePaths(root, root))
	require.Error(t, replayValidatePaths(root, filepath.Join(root, "output")))
	require.NoError(t, replayValidatePaths(root, root+"-output"))
	before, err := replaySourceHash(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "bytes"), []byte{0xff}, 0600))
	after, err := replaySourceHash(root)
	require.NoError(t, err)
	require.NotEqual(t, before, after)
}

// TestReplayPendingOrder retains conflicting evidence and the original store sequence.
func TestReplayPendingOrder(t *testing.T) {
	store := dataflow.NewStore()
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	facts := []basetypes.DataflowFact{
		{SourceFile: "z.go", SourceKey: "source", TargetID: "target", ValueAssumption: basetypes.ValueAssumptionMayAlias, Vias: []string{"original"}},
		{SourceFile: "a.go", SourceKey: "other", TargetID: "target"},
		{SourceFile: "z.go", SourceKey: "source", TargetID: "target", ValueAssumption: basetypes.ValueAssumptionControlFlow},
	}
	require.NoError(t, store.Append(t.Context(), facts))
	idx := &Indexer{pendingDataflowStore: store}
	first, err := replayPendingSnapshot(t.Context(), idx)
	require.NoError(t, err)
	require.Equal(t, facts, first)
	first[0].Vias[0] = "changed"
	second, err := replayPendingSnapshot(t.Context(), idx)
	require.NoError(t, err)
	require.Equal(t, facts, second)
	original, err := replayValueHash(second)
	require.NoError(t, err)
	second[0], second[2] = second[2], second[0]
	reordered, err := replayValueHash(second)
	require.NoError(t, err)
	require.NotEqual(t, original, reordered)
}
