package graph_sqlite

import (
	"os"
	"path/filepath"
	"runtime/pprof"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestPublicationReplayDiagnostic replays an explicit immutable external graph, never a checked-in fixture.
// Timings are diagnostic backend timings, not full indexing or Manager normalization measurements.
func TestPublicationReplayDiagnostic(t *testing.T) {
	source := os.Getenv("CODEINDEX_PUBLICATION_REPLAY_DB")
	if source == "" {
		t.Skip("requires an explicit external completed graph database")
	}
	src, err := OpenReadOnly(source)
	require.NoError(t, err)
	var nodes []*basetypes.Node
	var edges []*basetypes.Edge
	require.NoError(t, src.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
		var err error
		nodes, err = graph_store.ReadAllNodesStrict(t.Context(), reader)
		if err != nil {
			return err
		}
		edges, err = graph_store.ReadAllEdgesStrict(t.Context(), reader)
		return err
	}))
	require.NoError(t, src.Close())
	store, err := OpenNewPrivateWithOptions(filepath.Join(t.TempDir(), "replay.sqlite"), OpenOptions{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	if output := os.Getenv("CODEINDEX_PUBLICATION_REPLAY_PROFILE"); output != "" {
		profile, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		require.NoError(t, err)
		require.NoError(t, pprof.StartCPUProfile(profile))
		defer func() { pprof.StopCPUProfile(); require.NoError(t, profile.Close()) }()
	}
	require.NoError(t, store.BeginShadowLoadContext(t.Context()))
	pprof.SetGoroutineLabels(pprof.WithLabels(t.Context(), pprof.Labels("replay_phase", "nodes")))
	defer pprof.SetGoroutineLabels(t.Context())
	started := time.Now()
	for i := 0; i < len(nodes); i += 4096 {
		end := min(i+4096, len(nodes))
		require.NoError(t, store.AddShadowBatchContext(t.Context(), nodes[i:end], nil))
	}
	t.Logf("REPLAY nodes rows=%d elapsed=%s", len(nodes), time.Since(started))
	for _, label := range []string{"new_edges", "duplicate_edges"} {
		pprof.SetGoroutineLabels(pprof.WithLabels(t.Context(), pprof.Labels("replay_phase", label)))
		started = time.Now()
		for i := 0; i < len(edges); i += 4096 {
			end := min(i+4096, len(edges))
			require.NoError(t, store.AddShadowBatchContext(t.Context(), nil, edges[i:end]))
		}
		t.Logf("REPLAY %s rows=%d elapsed=%s", label, len(edges), time.Since(started))
	}
	pprof.SetGoroutineLabels(pprof.WithLabels(t.Context(), pprof.Labels("replay_phase", "restore_indexes")))
	started = time.Now()
	require.NoError(t, store.restorePrivateShadowIndexesContext(t.Context()))
	t.Logf("REPLAY restore_indexes elapsed=%s", time.Since(started))
	started = time.Now()
	pprof.SetGoroutineLabels(pprof.WithLabels(t.Context(), pprof.Labels("replay_phase", "finish_commit")))
	// Finish rechecks index restoration before commit; no lifecycle flags are bypassed.
	require.NoError(t, store.FinishShadowLoadContext(t.Context()))
	t.Logf("REPLAY finish_commit elapsed=%s", time.Since(started))
	var count int
	require.NoError(t, store.db.QueryRowContext(t.Context(), `SELECT count(*) FROM edges`).Scan(&count))
	require.Equal(t, len(edges), count)
}
