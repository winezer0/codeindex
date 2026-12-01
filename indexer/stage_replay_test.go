package indexer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/shadow"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/parser/basetypes"
)

type replayFixture struct {
	Indexer                 *Indexer
	Graph                   *graph_memory.Graph
	Pending                 []basetypes.DataflowFact
	Files                   []sourcewalk.WalkedFile
	Identity                replayGraphIdentity
	PendingHash, SourceHash string
	Parsed                  *IndexResult
}

type replayReport struct {
	Status, HashContract                            string
	Version                                         int
	Source, SourceHash, GoVersion                   string
	GOMAXPROCS                                      int
	Mode, CaptureIsolation, PendingOrder            string
	ArtifactHash                                    string
	AnalysisContract                                string
	Input                                           replayGraphIdentity
	PendingHash                                     string
	PendingCount, Files                             int
	Resolved                                        replayGraphIdentity
	Measurements                                    []replayMeasurement
	ImmutableInputVerified, ImmutableSourceVerified bool
}

// TestStageReplayDiagnostic explicitly replays a fixed pre-resolver graph without timing source parsing.
func TestStageReplayDiagnostic(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping explicit external stage replay in short mode")
	}
	root, output := os.Getenv("CODEINDEX_STAGE_REPLAY_ROOT"), os.Getenv("CODEINDEX_STAGE_REPLAY_OUTPUT")
	if root == "" && output == "" {
		t.Skip("requires explicit external source root and replay output")
	}
	require.NotEmpty(t, root)
	require.NotEmpty(t, output)
	root, err := filepath.Abs(root)
	require.NoError(t, err)
	output, err = filepath.Abs(output)
	require.NoError(t, err)
	require.NoError(t, replayValidatePaths(root, output))
	require.NoError(t, os.Mkdir(output, 0700))
	repeats := 2
	if setting := os.Getenv("CODEINDEX_STAGE_REPLAY_REPEATS"); setting != "" {
		repeats, err = strconv.Atoi(setting)
		require.NoError(t, err)
	}
	require.GreaterOrEqual(t, repeats, 2)
	var fixture *replayFixture
	artifact := os.Getenv("CODEINDEX_STAGE_REPLAY_INPUT")
	save := os.Getenv("CODEINDEX_STAGE_REPLAY_SAVE")
	require.False(t, artifact != "" && save != "", "input and save are mutually exclusive")
	if artifact != "" {
		fixture = replayLoadArtifact(t, root, artifact)
	} else {
		fixture = replayCapture(t, root)
		if save != "" {
			replaySaveArtifact(t, save, fixture)
			if os.Getenv("CODEINDEX_STAGE_REPLAY_CAPTURE_ONLY") == "1" {
				return
			}
			artifact = save
			fixture = replayLoadArtifact(t, root, artifact)
		}
	}
	require.False(t, os.Getenv("CODEINDEX_STAGE_REPLAY_CAPTURE_ONLY") == "1", "capture-only requires SAVE")
	artifactHash, err := replayArtifactIdentity(artifact)
	require.NoError(t, err)
	report := replayReport{Version: 1, Status: "running", HashContract: "raw-bytes-reflection-v1", Source: root, SourceHash: fixture.SourceHash, GoVersion: runtime.Version(), GOMAXPROCS: runtime.GOMAXPROCS(0),
		ArtifactHash: artifactHash, Mode: "no_semantic", CaptureIsolation: "in_process_parse_outside_timers", PendingOrder: "captured store order; ordered input fingerprint", AnalysisContract: contextContractSnapshot(true),
		Input: fixture.Identity, PendingHash: fixture.PendingHash, PendingCount: len(fixture.Pending), Files: len(fixture.Files)}
	defer func() {
		if t.Failed() {
			report.Status = "failed"
		}
		require.NoError(t, replayWriteJSON(filepath.Join(output, "replay.json"), report))
	}()
	for i := 1; i <= repeats; i++ {
		record, err := replaySnapshot(t.Context(), fixture.Graph, replayMeasurementSpec{Output: output, Stage: "snapshot", Iteration: i})
		require.NoError(t, err)
		report.Measurements = append(report.Measurements, record)
		t.Logf("REPLAY snapshot %d elapsed_ns=%d alloc=%d", i, record.ElapsedNS, record.AllocatedBytes)
	}
	if os.Getenv("CODEINDEX_STAGE_REPLAY_PROFILE") == "1" {
		record, err := replaySnapshot(t.Context(), fixture.Graph, replayMeasurementSpec{Output: output, Stage: "snapshot-profile", Iteration: 1, Profile: true})
		require.NoError(t, err)
		report.Measurements = append(report.Measurements, record)
	}
	var resolved *graph_memory.Graph
	for i := 1; i <= repeats; i++ {
		idx := replayFreshIndexer(t, fixture)
		var result Phase3Report
		record, err := replayMeasure(replayMeasurementSpec{Output: output, Stage: "resolver", Iteration: i}, func() error { var err error; result, err = idx.Phase3ResolveGraphReport(t.Context()); return err })
		require.NoError(t, err)
		report.Measurements = append(report.Measurements, record)
		identity, err := replayGraphHash(t.Context(), idx.graph.(*graph_memory.Graph))
		require.NoError(t, err)
		if i == 1 {
			report.Resolved = identity
			resolved = idx.graph.(*graph_memory.Graph)
		} else {
			require.Equal(t, report.Resolved, identity)
		}
		t.Logf("REPLAY resolver %d elapsed_ns=%d alloc=%d pending=%d", i, record.ElapsedNS, record.AllocatedBytes, result.UnresolvedDataflowFacts)
		require.NoError(t, idx.Close())
		current, err := replayGraphHash(t.Context(), fixture.Graph)
		require.NoError(t, err)
		require.Equal(t, fixture.Identity, current)
	}
	for i := 1; i <= repeats; i++ {
		record, err := replayPublication(t.Context(), fixture, resolved, replayMeasurementSpec{Output: output, Stage: "publication", Iteration: i})
		require.NoError(t, err)
		report.Measurements = append(report.Measurements, record)
		current, err := replayGraphHash(t.Context(), resolved)
		require.NoError(t, err)
		require.Equal(t, report.Resolved, current)
		t.Logf("REPLAY publication %d elapsed_ns=%d alloc=%d", i, record.ElapsedNS, record.AllocatedBytes)
	}
	current, err := replayGraphHash(t.Context(), fixture.Graph)
	require.NoError(t, err)
	require.Equal(t, fixture.Identity, current)
	report.ImmutableInputVerified = true
	after, err := replaySourceHash(root)
	require.NoError(t, err)
	require.Equal(t, fixture.SourceHash, after)
	report.ImmutableSourceVerified = true
	finalArtifactHash, err := replayArtifactIdentity(artifact)
	require.NoError(t, err)
	require.Equal(t, artifactHash, finalArtifactHash)
	report.Status = "completed"
}

// replayPublication uses the full production drain and always closes its independent private store.
func replayPublication(ctx context.Context, fixture *replayFixture, source *graph_memory.Graph, spec replayMeasurementSpec) (record replayMeasurement, err error) {
	stage, err := source.CloneContext(ctx)
	if err != nil {
		return record, err
	}
	disk, err := graph_sqlite.OpenNewPrivateWithOptions(filepath.Join(spec.Output, fmt.Sprintf("publication-%d.sqlite", spec.Iteration)), graph_sqlite.OpenOptions{MaxOpenConnections: 4, PageCacheBytes: 8 << 20})
	if err != nil {
		return record, err
	}
	defer func() { err = errors.Join(err, disk.Close()) }()
	manager := fixture.Indexer.shadowManager()
	swap := shadow.SwapResult{Active: true, Shadow: stage, Disk: disk}
	record, err = replayMeasure(spec, func() error { return manager.Drain(ctx, &swap, fixture.Files) })
	if err == nil {
		err = graph_store.AuditGraphContext(ctx, disk)
	}
	runtime.KeepAlive(source)
	return record, err
}

// replayCapture retains pending ownership and captures actual Phase 2 output exactly once per process.
func replayCapture(t *testing.T, root string) *replayFixture {
	t.Helper()
	hash, err := replaySourceHash(root)
	require.NoError(t, err)
	cfg := replayConfig()
	graph := graph_memory.New()
	idx, err := New(graph, NewRegistry(), cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	idx.Phase0PreScanContext(t.Context(), root)
	require.NotNil(t, idx.prectx)
	idx.managePendingDataflow = false
	parsed, err := idx.indexPrecontext(t.Context(), idx.prectx, false)
	idx.managePendingDataflow = true
	require.NoError(t, err)
	require.Empty(t, parsed.FailedFiles)
	require.Zero(t, parsed.QuarantinedFiles)
	require.Zero(t, parsed.SkippedFiles)
	require.NoError(t, idx.Phase2EnrichGraph(t.Context()))
	pending, err := replayPendingSnapshot(t.Context(), idx)
	require.NoError(t, err)
	pendingHash, err := replayValueHash(pending)
	require.NoError(t, err)
	identity, err := replayGraphHash(t.Context(), graph)
	require.NoError(t, err)
	files, err := replayWalkFiles(t.Context(), idx)
	require.NoError(t, err)
	require.Equal(t, parsed.FileCount, len(files))
	t.Logf("REPLAY captured files=%d nodes=%d edges=%d pending=%d input=%s", len(files), identity.Nodes, identity.Edges, len(pending), identity.Facts)
	return &replayFixture{Indexer: idx, Graph: graph, Pending: pending, Files: files, Identity: identity, PendingHash: pendingHash, SourceHash: hash, Parsed: parsed}
}

// replayFreshIndexer restores isolated graph and pending facts without copying lifecycle locks or caches.
func replayFreshIndexer(t *testing.T, fixture *replayFixture) *Indexer {
	t.Helper()
	graph, err := fixture.Graph.CloneContext(t.Context())
	require.NoError(t, err)
	identity, err := replayGraphHash(t.Context(), graph)
	require.NoError(t, err)
	require.Equal(t, fixture.Identity, identity)
	cfg := fixture.Indexer.config
	idx, err := New(graph, fixture.Indexer.registry, cfg, nil)
	require.NoError(t, err)
	idx.prectx = fixture.Indexer.prectx
	idx.rootPath, idx.repoPrefix, idx.workspaceID = fixture.Indexer.rootPath, fixture.Indexer.repoPrefix, fixture.Indexer.workspaceID
	idx.workspaceFn = fixture.Indexer.workspaceFn
	require.NoError(t, idx.pendingDataflowStore.Append(t.Context(), fixture.Pending))
	return idx
}

// replaySnapshot includes the actual backend read-lease construction and excludes setup/fingerprints.
func replaySnapshot(ctx context.Context, graph *graph_memory.Graph, spec replayMeasurementSpec) (replayMeasurement, error) {
	record, err := replayMeasure(spec, func() error {
		return graph.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
			_, err := graph_store.ReadNodeCountStrict(ctx, reader)
			return err
		})
	})
	runtime.KeepAlive(graph)
	return record, err
}
