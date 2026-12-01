package indexer

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

const replayArtifactVersion = 1

type replayArtifactManifest struct {
	Version                                                                        int
	Status, Contract, SourceHash, ContextHash, PendingHash, FilesHash, PayloadHash string
	Identity                                                                       replayGraphIdentity
	PendingCount                                                                   int
	Files                                                                          []sourcewalk.WalkedFile
}

// replayFileHash fingerprints artifact bytes without loading the full payload in memory.
func replayFileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), errors.Join(err, f.Close())
}

// replaySaveArtifact writes a new external fixture and publishes its manifest only after success.
func replaySaveArtifact(t *testing.T, path string, fixture *replayFixture) {
	t.Helper()
	unknown := make([]string, 0)
	types := replayWireTypes()
	for name := range fixture.Identity.MetaTypeCounts {
		if types[name] == nil {
			unknown = append(unknown, name)
		}
	}
	require.Empty(t, unknown, "unsupported native metadata types; extend registry explicitly before capture")
	require.NoError(t, replayValidatePaths(fixture.Indexer.rootPath, path))
	require.NoError(t, os.Mkdir(path, 0700))
	manifest := replayArtifactManifest{Version: replayArtifactVersion, Status: "completed", Contract: contextContractSnapshot(true), SourceHash: fixture.SourceHash, PendingHash: fixture.PendingHash, Identity: fixture.Identity, PendingCount: len(fixture.Pending), Files: fixture.Files}
	var err error
	manifest.ContextHash, err = replayContextHash(fixture.Indexer)
	require.NoError(t, err)
	manifest.FilesHash, err = replayValueHash(fixture.Files)
	require.NoError(t, err)
	file, err := os.OpenFile(filepath.Join(path, "records.gob"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	require.NoError(t, err)
	closed := false
	t.Cleanup(func() {
		if !closed {
			require.NoError(t, file.Close())
		}
	})
	writer := bufio.NewWriterSize(file, 1<<20)
	encoder := gob.NewEncoder(writer)
	write := func(value any) {
		t.Helper()
		wire, err := replayEncodeValue(reflect.ValueOf(value), 0)
		require.NoError(t, err)
		// Decode before accepting the fixture, so unknown native metadata types fail at capture time.
		decoded, err := replayDecodeValue(wire, reflect.TypeOf(value), types, 0)
		require.NoError(t, err)
		before, err := replayValueHash(value)
		require.NoError(t, err)
		after, err := replayValueHash(decoded.Interface())
		require.NoError(t, err)
		require.Equal(t, before, after)
		require.NoError(t, encoder.Encode(wire))
	}
	// Rows remain in captured order. Metadata and candidate arrays are never sorted.
	scopes, err := fixture.Graph.ListScopesContext(t.Context(), scope.ScopeFilter{})
	require.NoError(t, err)
	write(scopes)
	for node := range fixture.Graph.SnapshotNodes() {
		write(node)
	}
	for edge := range fixture.Graph.SnapshotEdges() {
		write(edge)
	}
	write(fixture.Graph.SnapshotImportBindings())
	sidecars, err := fixture.Graph.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	write(sidecars)
	write(fixture.Pending)
	require.NoError(t, writer.Flush())
	require.NoError(t, file.Close())
	closed = true
	manifest.PayloadHash, err = replayFileHash(filepath.Join(path, "records.gob"))
	require.NoError(t, err)
	after, err := replaySourceHash(fixture.Indexer.rootPath)
	require.NoError(t, err)
	require.Equal(t, fixture.SourceHash, after)
	require.NoError(t, replayWriteJSON(filepath.Join(path, "manifest.json"), manifest))
}

// replayLoadArtifact restores the same native facts without parsing or Phase 2 enrichment.
func replayLoadArtifact(t *testing.T, root, path string) *replayFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	require.NoError(t, err)
	manifest, err := replayReadManifest(raw)
	require.NoError(t, err)
	payloadHash, err := replayFileHash(filepath.Join(path, "records.gob"))
	require.NoError(t, err)
	require.Equal(t, manifest.PayloadHash, payloadHash)
	sourceHash, err := replaySourceHash(root)
	require.NoError(t, err)
	require.Equal(t, manifest.SourceHash, sourceHash)
	cfg := replayConfig()
	graph := graph_memory.New()
	idx, err := New(graph, NewRegistry(), cfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, idx.Close()) })
	idx.Phase0PreScanContext(t.Context(), root)
	contextHash, err := replayContextHash(idx)
	require.NoError(t, err)
	require.Equal(t, manifest.ContextHash, contextHash)
	files, err := replayWalkFiles(t.Context(), idx)
	require.NoError(t, err)
	filesHash, err := replayValueHash(files)
	require.NoError(t, err)
	require.Equal(t, manifest.FilesHash, filesHash)
	file, err := os.Open(filepath.Join(path, "records.gob"))
	require.NoError(t, err)
	defer file.Close()
	decoder := gob.NewDecoder(bufio.NewReaderSize(file, 1<<20))
	types := replayWireTypes()
	read := func(target any) {
		t.Helper()
		var wire replayWireValue
		require.NoError(t, decoder.Decode(&wire))
		value, err := replayDecodeValue(wire, reflect.TypeOf(target).Elem(), types, 0)
		require.NoError(t, err)
		reflect.ValueOf(target).Elem().Set(value)
	}
	var scopes []scope.CodeScope
	read(&scopes)
	for _, codeScope := range scopes {
		require.NoError(t, graph.RegisterScopeContext(t.Context(), codeScope))
	}
	nodes := make([]*basetypes.Node, manifest.Identity.Nodes)
	for i := range nodes {
		read(&nodes[i])
	}
	edges := make([]*basetypes.Edge, manifest.Identity.Edges)
	for i := range edges {
		read(&edges[i])
	}
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, edges))
	var bindings []graph_store.ImportBinding
	read(&bindings)
	require.NoError(t, graph.UpsertImportBindingsInScopeContext(t.Context(), bindings))
	var sidecars graph_store.SidecarSnapshot
	read(&sidecars)
	require.NoError(t, graph.ApplySidecarSnapshotContext(t.Context(), sidecars))
	var pending []basetypes.DataflowFact
	read(&pending)
	var extra replayWireValue
	require.ErrorIs(t, decoder.Decode(&extra), io.EOF)
	identity, err := replayGraphHash(t.Context(), graph)
	require.NoError(t, err)
	require.Equal(t, manifest.Identity, identity)
	pendingHash, err := replayValueHash(pending)
	require.NoError(t, err)
	require.Equal(t, manifest.PendingHash, pendingHash)
	require.Len(t, pending, manifest.PendingCount)
	fixture := &replayFixture{Indexer: idx, Graph: graph, Pending: pending, Files: files, Identity: identity, PendingHash: pendingHash, SourceHash: sourceHash}
	t.Logf("REPLAY loaded files=%d nodes=%d edges=%d pending=%d payload=%s", len(files), identity.Nodes, identity.Edges, len(pending), payloadHash)
	return fixture
}

// replayConfig centralizes the exact capture and restored-run configuration.
func replayConfig() IndexConfig {
	cfg := DefaultConfig()
	cfg.MaxWorkers = 4
	cfg.ExcludeTests = true
	cfg.EnableSemanticPhase = false
	cfg.EnableGoAnalysis = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.CrashIsolation = false
	return cfg
}

// replayArtifactIdentity reports the immutable external input identity for comparisons.
func replayArtifactIdentity(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	manifest, err := replayFileHash(filepath.Join(path, "manifest.json"))
	if err != nil {
		return "", err
	}
	payload, err := replayFileHash(filepath.Join(path, "records.gob"))
	if err != nil {
		return "", err
	}
	return replayValueHash([]string{manifest, payload})
}

// replayReadManifest rejects partial, incompatible or structurally invalid fixture manifests.
func replayReadManifest(raw []byte) (replayArtifactManifest, error) {
	var manifest replayArtifactManifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return manifest, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return manifest, fmt.Errorf("fixture manifest has trailing content")
	}
	if manifest.Version != replayArtifactVersion || manifest.Status != "completed" || manifest.Contract != contextContractSnapshot(true) {
		return manifest, fmt.Errorf("incompatible or incomplete fixture manifest")
	}
	if manifest.Identity.Nodes < 0 || manifest.Identity.Edges < 0 || manifest.PendingCount < 0 {
		return manifest, fmt.Errorf("invalid fixture row counts")
	}
	for _, hash := range []string{manifest.SourceHash, manifest.ContextHash, manifest.PendingHash, manifest.FilesHash, manifest.PayloadHash, manifest.Identity.Facts, manifest.Identity.MetaTypes} {
		decoded, err := hex.DecodeString(hash)
		if err != nil || len(decoded) != sha256.Size {
			return manifest, fmt.Errorf("invalid fixture identity hash")
		}
	}
	return manifest, nil
}
