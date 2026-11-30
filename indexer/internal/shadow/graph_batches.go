package shadow

import (
	"context"
	"fmt"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/parser/basetypes"
)

const (
	normalizeNodeFailed = "indexer: normalize shadow node: %w"
	normalizeEdgeFailed = "indexer: normalize shadow edge: %w"
	writeNodesFailed    = "indexer: drain nodes: %w"
	writeEdgesFailed    = "indexer: drain edges: %w"
)

// batchStats measures successful writes without retaining published graph facts.
type batchStats struct {
	batches  int
	rows     int
	duration time.Duration
}

// write records a nonempty bounded batch after the backend accepts it.
func (s *batchStats) write(ctx context.Context, backend atomicBackend, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if len(nodes)+len(edges) == 0 {
		return nil
	}
	started := time.Now()
	if err := backend.AddShadowBatchContext(ctx, nodes, edges); err != nil {
		return err
	}
	s.duration += time.Since(started)
	s.batches++
	s.rows += len(nodes) + len(edges)
	return nil
}

// writeNodes normalizes detached nodes and records identity changes for edge publication.
func (m *Manager) writeNodes(ctx context.Context, backend atomicBackend, source *graph_memory.Graph) (map[string]string, batchStats, error) {
	stats := batchStats{}
	chunkSize := DrainBatch()
	batch := make([]*basetypes.Node, 0, chunkSize)
	nodeIDs := make(map[string]string)
	for node := range source.SnapshotNodes() {
		oldID := ""
		if node != nil {
			oldID = node.ID
		}
		if err := graphboundary.NormalizeScopedNode(node, m.RepoPrefix, m.WorkspaceID); err != nil {
			return nil, stats, fmt.Errorf(normalizeNodeFailed, err)
		}
		if node != nil && oldID != "" && oldID != node.ID {
			nodeIDs[oldID] = node.ID
		}
		batch = append(batch, node)
		if len(batch) < chunkSize {
			continue
		}
		if err := stats.write(ctx, backend, batch, nil); err != nil {
			return nil, stats, fmt.Errorf(writeNodesFailed, err)
		}
		batch = batch[:0]
	}
	if err := stats.write(ctx, backend, batch, nil); err != nil {
		return nil, stats, fmt.Errorf(writeNodesFailed, err)
	}
	return nodeIDs, stats, nil
}

// writeEdges rewrites detached edge references before publishing bounded batches.
func (m *Manager) writeEdges(ctx context.Context, backend atomicBackend, source *graph_memory.Graph, nodeIDs map[string]string) (batchStats, error) {
	stats := batchStats{}
	chunkSize := DrainBatch()
	batch := make([]*basetypes.Edge, 0, chunkSize)
	for edge := range source.SnapshotEdges() {
		if err := m.normalizeEdge(edge, nodeIDs); err != nil {
			return stats, fmt.Errorf(normalizeEdgeFailed, err)
		}
		batch = append(batch, edge)
		if len(batch) < chunkSize {
			continue
		}
		if err := stats.write(ctx, backend, nil, batch); err != nil {
			return stats, fmt.Errorf(writeEdgesFailed, err)
		}
		batch = batch[:0]
	}
	if err := stats.write(ctx, backend, nil, batch); err != nil {
		return stats, fmt.Errorf(writeEdgesFailed, err)
	}
	return stats, nil
}

// normalizeEdge keeps endpoint and candidate references aligned with normalized nodes.
func (m *Manager) normalizeEdge(edge *basetypes.Edge, nodeIDs map[string]string) error {
	if edge == nil {
		return nil
	}
	if id, ok := nodeIDs[edge.From]; ok {
		edge.From = id
	}
	if id, ok := nodeIDs[edge.To]; ok {
		edge.To = id
	}
	graphboundary.RewriteCandidateMetadataIDs(edge, nodeIDs)
	return graphboundary.NormalizeScopedEdge(edge, m.RepoPrefix, m.WorkspaceID)
}
