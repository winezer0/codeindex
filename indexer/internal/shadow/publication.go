package shadow

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/internal/logging"
	"github.com/winezer0/codeindex/scope"
)

const (
	metadataBuilderUnavailable = "indexer: shadow metadata builder is unavailable"
	buildMetadataFailed        = "indexer: build shadow metadata: %w"
	readSidecarsFailed         = "read shadow sidecars: %w"
	readNodeCountFailed        = "read shadow node count: %w"
	readEdgeCountFailed        = "read shadow edge count: %w"
	beginPublicationFailed     = "indexer: begin scoped shadow load: %w"
	finishPublicationFailed    = "indexer: finish shadow load: %w"
	stageBindingsFailed        = "indexer: stage shadow import bindings: %w"
	stageMetadataFailed        = "indexer: stage shadow metadata: %w"
	stageSidecarsFailed        = "indexer: stage shadow sidecars: %w"
)

// publicationMetadata contains freshness facts prepared before the transaction begins.
type publicationMetadata struct {
	mtimes map[string]int64
	state  graph_store.RepoIndexState
}

// Drain publishes prepared facts atomically; nil files represents an empty complete file ledger.
func (m *Manager) Drain(ctx context.Context, res *SwapResult, files []sourcewalk.WalkedFile) (err error) {
	if !res.Active {
		return nil
	}
	backend, err := publicationBackend(res.Disk)
	if err != nil {
		return err
	}
	metadata, err := m.prepareMetadata(ctx, res, files)
	if err != nil {
		return err
	}
	sidecars := res.Sidecars
	if sidecars == nil {
		snapshot, err := res.Shadow.SidecarSnapshotContext(ctx)
		if err != nil {
			return fmt.Errorf(readSidecarsFailed, err)
		}
		sidecars = &snapshot
	}
	if err := m.logDrainStart(ctx, res); err != nil {
		return err
	}
	repository := scope.RepositoryScope{WorkspaceID: m.WorkspaceID, RepoPrefix: m.RepoPrefix}
	if err := backend.BeginShadowLoadForRepoContext(ctx, repository); err != nil {
		return fmt.Errorf(beginPublicationFailed, err)
	}
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, backend.AbortShadowLoadContext(context.WithoutCancel(ctx)))
		}
	}()
	nodeIDs, nodes, err := m.writeNodes(ctx, backend, res.Shadow)
	if err != nil {
		return err
	}
	edges, err := m.writeEdges(ctx, backend, res.Shadow, nodeIDs)
	if err != nil {
		return err
	}
	bindings, bindingDuration, err := stageAuxiliaryFacts(ctx, backend, res, metadata, *sidecars)
	if err != nil {
		return err
	}
	started := time.Now()
	if err := backend.FinishShadowLoadContext(ctx); err != nil {
		return fmt.Errorf(finishPublicationFailed, err)
	}
	commitDuration := time.Since(started)
	committed = true
	res.MetadataCommitted = true
	res.Shadow.ReleaseSnapshot()
	res.Sidecars = nil
	m.Logger.InfoContext(ctx, "indexer: drain complete",
		slog.String("repo", m.RepoPrefix),
		slog.Int("node_batches", nodes.batches), slog.Int("node_rows", nodes.rows), slog.Int64("node_write_ms", nodes.duration.Milliseconds()),
		slog.Int("edge_batches", edges.batches), slog.Int("edge_rows", edges.rows), slog.Int64("edge_write_ms", edges.duration.Milliseconds()),
		slog.Int64("commit_ms", commitDuration.Milliseconds()), slog.Int("import_bindings", bindings), slog.Int64("import_bindings_ms", bindingDuration.Milliseconds()),
	)
	return nil
}

// prepareMetadata reads repository-local statistics after projection, including empty repositories.
func (m *Manager) prepareMetadata(ctx context.Context, res *SwapResult, files []sourcewalk.WalkedFile) (publicationMetadata, error) {
	if m.BuildMetadata == nil {
		return publicationMetadata{}, fmt.Errorf(metadataBuilderUnavailable)
	}
	mtimes, state, err := m.BuildMetadata(ctx, files, res.Shadow)
	if err != nil {
		return publicationMetadata{}, fmt.Errorf(buildMetadataFailed, err)
	}
	return publicationMetadata{mtimes: mtimes, state: state}, nil
}

// stageAuxiliaryFacts keeps bindings, freshness and sidecars in the graph transaction.
func stageAuxiliaryFacts(ctx context.Context, backend atomicBackend, res *SwapResult, metadata publicationMetadata, sidecars graph_store.SidecarSnapshot) (int, time.Duration, error) {
	started := time.Now()
	bindings := res.Shadow.SnapshotImportBindings()
	if len(bindings) > 0 {
		if err := backend.AddShadowImportBindingsContext(ctx, bindings); err != nil {
			return 0, 0, fmt.Errorf(stageBindingsFailed, err)
		}
	}
	bindingDuration := time.Since(started)
	if err := backend.AddShadowMetadataContext(ctx, metadata.mtimes, metadata.state); err != nil {
		return 0, 0, fmt.Errorf(stageMetadataFailed, err)
	}
	if err := backend.AddShadowSidecarsContext(ctx, sidecars); err != nil {
		return 0, 0, fmt.Errorf(stageSidecarsFailed, err)
	}
	return len(bindings), bindingDuration, nil
}

// logDrainStart reports source counts before any persistent transaction is opened.
func (m *Manager) logDrainStart(ctx context.Context, res *SwapResult) error {
	if m.Logger == nil {
		m.Logger = logging.Nop()
	}
	nodes, err := graph_store.ReadNodeCountStrict(ctx, res.Shadow)
	if err != nil {
		return fmt.Errorf(readNodeCountFailed, err)
	}
	edges, err := graph_store.ReadEdgeCountStrict(ctx, res.Shadow)
	if err != nil {
		return fmt.Errorf(readEdgeCountFailed, err)
	}
	m.Logger.InfoContext(ctx, "indexer: drain start (shadow → disk)", slog.String("repo", m.RepoPrefix), slog.Int("shadow_nodes", nodes), slog.Int("shadow_edges", edges))
	return nil
}
