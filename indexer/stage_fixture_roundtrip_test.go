package indexer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestReplayArtifactRoundTrip validates complete isolated restoration with an ordered pending store.
func TestReplayArtifactRoundTrip(t *testing.T) {
	root := t.TempDir()
	graph := replayUnitGraph(t)
	idx, err := New(graph, NewRegistry(), replayConfig(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	idx.Phase0PreScanContext(t.Context(), root)
	identity, err := replayGraphHash(t.Context(), graph)
	require.NoError(t, err)
	files, err := replayWalkFiles(t.Context(), idx)
	require.NoError(t, err)
	sourceHash, err := replaySourceHash(root)
	require.NoError(t, err)
	pending := []basetypes.DataflowFact{{SourceKey: "first", Vias: []string{"original"}}, {SourceKey: "second"}, {SourceKey: "first", ValueAssumption: basetypes.ValueAssumptionMayAlias}}
	pendingHash, err := replayValueHash(pending)
	require.NoError(t, err)
	fixture := &replayFixture{Indexer: idx, Graph: graph, Pending: pending, Files: files, Identity: identity, PendingHash: pendingHash, SourceHash: sourceHash}
	path := filepath.Join(t.TempDir(), "artifact")
	replaySaveArtifact(t, path, fixture)
	before, err := replayArtifactIdentity(path)
	require.NoError(t, err)
	restored := replayLoadArtifact(t, root, path)
	require.Equal(t, fixture.Identity, restored.Identity)
	require.Equal(t, fixture.Pending, restored.Pending)
	restored.Pending[0].Vias[0] = "changed"
	require.Equal(t, "original", fixture.Pending[0].Vias[0])
	var wait sync.WaitGroup
	for i := 0; i < 3; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			got, err := replayFileHash(filepath.Join(path, "records.gob"))
			require.NoError(t, err)
			require.NotEmpty(t, got)
		}()
	}
	wait.Wait()
	again := replayLoadArtifact(t, root, path)
	require.Equal(t, fixture.Pending, again.Pending)
	after, err := replayArtifactIdentity(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
	// A payload mutation is observable independently of the manifest.
	f, err := os.OpenFile(filepath.Join(path, "records.gob"), os.O_APPEND|os.O_WRONLY, 0600)
	require.NoError(t, err)
	_, err = f.Write([]byte{0})
	require.NoError(t, err)
	require.NoError(t, f.Close())
	after, err = replayArtifactIdentity(path)
	require.NoError(t, err)
	require.NotEqual(t, before, after)
}

// TestReplayManifestRejectsIncompleteInputs prevents accidental reuse of partial or incompatible captures.
func TestReplayManifestRejectsIncompleteInputs(t *testing.T) {
	hash := strings.Repeat("a", 64)
	valid := replayArtifactManifest{Version: replayArtifactVersion, Status: "completed", Contract: contextContractSnapshot(true), SourceHash: hash, ContextHash: hash, PendingHash: hash, FilesHash: hash, PayloadHash: hash, Identity: replayGraphIdentity{Facts: hash, MetaTypes: hash}}
	raw, err := json.Marshal(valid)
	require.NoError(t, err)
	_, err = replayReadManifest(raw)
	require.NoError(t, err)
	for _, change := range []func(*replayArtifactManifest){
		func(m *replayArtifactManifest) { m.Version++ }, func(m *replayArtifactManifest) { m.Status = "running" }, func(m *replayArtifactManifest) { m.Contract = "old" }, func(m *replayArtifactManifest) { m.PayloadHash = "" }, func(m *replayArtifactManifest) { m.PendingCount = -1 },
	} {
		invalid := valid
		change(&invalid)
		raw, err := json.Marshal(invalid)
		require.NoError(t, err)
		_, err = replayReadManifest(raw)
		require.Error(t, err)
	}
	for _, raw := range []string{`{`, `{"unknown":true}`, `{} {}`} {
		_, err := replayReadManifest([]byte(raw))
		require.Error(t, err)
	}
}
