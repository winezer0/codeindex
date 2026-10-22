// Package hotspot owns call metrics and structural hotspot scoring.
package hotspot

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const sourceBatchSize = 64
const targetBatchSize = 256

// Metrics counts stored Calls edges without deduplicating their targets.
type Metrics struct {
	FanIn          int
	FanOut         int
	ProjectFanOut  int
	ExternalFanOut int
	UnknownFanOut  int
}

// Collect reads call metrics in batches, including targets outside the candidate scope.
func Collect(ctx context.Context, store graph_store.ContextReader, nodes []*basetypes.Node) (map[string]Metrics, error) {
	ids := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node != nil {
			ids = append(ids, node.ID)
		}
	}
	metrics := make(map[string]Metrics, len(ids))
	agg, aggregated := store.(graph_store.ContextNodeFanAggregator)
	if aggregated && len(ids) > 0 {
		rows, err := agg.NodeFanCountsContext(ctx, ids, []basetypes.EdgeKind{basetypes.EdgeCalls}, nil)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			metrics[row.NodeID] = Metrics{FanIn: row.FanIn}
		}
	}
	for start := 0; start < len(ids); start += sourceBatchSize {
		batch := ids[start:min(start+sourceBatchSize, len(ids))]
		if err := collectBatch(ctx, store, batch, metrics, aggregated); err != nil {
			return nil, err
		}
	}
	return metrics, nil
}

// collectBatch bounds source reads and preserves backend failures.
func collectBatch(ctx context.Context, store graph_store.ContextReader, ids []string, metrics map[string]Metrics, aggregated bool) error {
	edges, err := graph_store.ReadOutEdgesByNodeIDsStrict(ctx, store, ids)
	if err != nil {
		return err
	}
	targets, err := readTargets(ctx, store, edges)
	if err != nil {
		return err
	}
	if !aggregated {
		incoming, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, store, ids)
		if err != nil {
			return err
		}
		for _, id := range ids {
			metrics[id] = Metrics{FanIn: countCalls(incoming[id])}
		}
	}
	for _, id := range ids {
		metric := metrics[id]
		for _, edge := range edges[id] {
			if edge != nil && edge.Kind == basetypes.EdgeCalls {
				metric.addCall(edge, targets[edge.To])
			}
		}
		metrics[id] = metric
	}
	return nil
}

// readTargets deduplicates only node lookups, never the counted call edges.
func readTargets(ctx context.Context, store graph_store.ContextReader, edges map[string][]*basetypes.Edge) (map[string]*basetypes.Node, error) {
	seen := make(map[string]bool)
	ids := make([]string, 0)
	for _, values := range edges {
		for _, edge := range values {
			if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To != "" && !seen[edge.To] {
				seen[edge.To] = true
				ids = append(ids, edge.To)
			}
		}
	}
	targets := make(map[string]*basetypes.Node, len(ids))
	for start := 0; start < len(ids); start += targetBatchSize {
		batch, err := store.GetNodesByIDsContext(ctx, ids[start:min(start+targetBatchSize, len(ids))])
		if err != nil {
			return nil, err
		}
		for id, node := range batch {
			targets[id] = node
		}
	}
	return targets, nil
}

// addCall uses explicit external evidence first; absent classification stays unknown.
func (m *Metrics) addCall(edge *basetypes.Edge, target *basetypes.Node) {
	m.FanOut++
	switch {
	case basetypes.IsExternalNode(target) || basetypes.IsExternalEdge(edge):
		m.ExternalFanOut++
	case target != nil && basetypes.IsLocalModuleClass(target.ModuleClass):
		m.ProjectFanOut++
	case basetypes.IsLocalModuleClass(edge.TargetModuleClass):
		m.ProjectFanOut++
	default:
		m.UnknownFanOut++
	}
}

// countCalls counts each stored Calls edge once, including repeated destinations.
func countCalls(edges []*basetypes.Edge) int {
	count := 0
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls {
			count++
		}
	}
	return count
}
