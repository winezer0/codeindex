package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// shadowEndpointCacheCapacity bounds per-index memory while retaining recently
// staged IDs that are commonly referenced by later resolver batches.
const shadowEndpointCacheCapacity = 65536

// shadowEndpointCache stores positive endpoint IDs from one shadow transaction.
// It is accessed only while Store.writeMu is held, and is reset with that
// transaction so IDs removed by a repository replacement cannot go stale.
type shadowEndpointCache struct {
	ids   map[string]struct{}
	order []string
	next  int
}

func (c *shadowEndpointCache) reset() {
	c.ids = nil
	c.order = nil
	c.next = 0
}

func (c *shadowEndpointCache) contains(id string) bool {
	_, ok := c.ids[id]
	return ok
}

func (c *shadowEndpointCache) add(id string) {
	if id == "" {
		return
	}
	if c.ids == nil {
		c.ids = make(map[string]struct{}, min(shadowEndpointCacheCapacity, 1024))
		c.order = make([]string, 0, min(shadowEndpointCacheCapacity, 1024))
	}
	if _, exists := c.ids[id]; exists {
		return
	}
	if len(c.order) < shadowEndpointCacheCapacity {
		c.order = append(c.order, id)
		c.ids[id] = struct{}{}
		return
	}
	old := c.order[c.next]
	delete(c.ids, old)
	c.order[c.next] = id
	c.ids[id] = struct{}{}
	c.next = (c.next + 1) % shadowEndpointCacheCapacity
}

// validateShadowEdgeEndpointsContext keeps the scoped endpoint contract while
// avoiding full node materialization for valid edge batches. On an invalid
// endpoint it falls back to the regular validator so candidate diagnostics
// retain the same node details as before.
func (s *Store) validateShadowEdgeEndpointsContext(ctx context.Context, batchNodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := graph_store.ValidateScopedPersistedEdges(edges); err != nil {
		return err
	}

	batch := make(map[string]*basetypes.Node, len(batchNodes))
	known := make(map[string]struct{}, len(batchNodes)+len(edges)*2)
	ids := make([]string, 0, len(edges)*2)
	seen := make(map[string]struct{}, len(edges)*2)
	for _, node := range batchNodes {
		if node != nil && node.ID != "" {
			batch[node.ID] = node
			known[node.ID] = struct{}{}
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		for _, id := range []string{edge.From, edge.To} {
			if id == "" || basetypes.IsCanonicalUnresolvedTarget(id) {
				continue
			}
			if _, ok := seen[id]; !ok {
				seen[id] = struct{}{}
				ids = append(ids, id)
			}
			if s.shadowEndpoints.contains(id) {
				known[id] = struct{}{}
			}
		}
	}

	missingLookup := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, ok := known[id]; ok || s.shadowEndpoints.contains(id) {
			continue
		}
		missingLookup = append(missingLookup, id)
	}
	existing, err := s.queryExistingNodeIDsContext(ctx, missingLookup)
	if err != nil {
		return err
	}
	for id := range existing {
		known[id] = struct{}{}
	}

	valid := true
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if _, ok := known[edge.From]; !ok {
			valid = false
			break
		}
		if basetypes.IsResolvedTarget(edge.To) {
			if _, ok := known[edge.To]; !ok {
				valid = false
				break
			}
		}
	}
	if valid {
		return nil
	}

	// Invalid endpoint diagnostics include candidate node names and locations.
	// Materialize the original set only on this error path.
	existingNodes, err := s.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return err
	}
	for id, node := range existingNodes {
		batch[id] = node
	}
	return graph_store.ValidateScopedEdgeEndpoints(batch, edges)
}

func (s *Store) queryExistingNodeIDsContext(ctx context.Context, ids []string) (map[string]struct{}, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	existing := make(map[string]struct{}, len(ids))
	queryer := s.readQueryer(ctx)
	for start := 0; start < len(ids); start += lookupChunkSize {
		end := start + lookupChunkSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		query := `SELECT id FROM nodes WHERE id IN (` + inPlaceholders(len(chunk)) + `)`
		rows, err := queryer.QueryContext(ctx, query, toAnyArgs(chunk)...)
		if err != nil {
			return nil, backendErr("shadow_validate_edge_endpoint_ids", err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return nil, backendErr("shadow_scan_edge_endpoint_id", err)
			}
			existing[id] = struct{}{}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, backendErr("shadow_read_edge_endpoint_ids", err)
		}
		if err := rows.Close(); err != nil {
			return nil, backendErr("shadow_close_edge_endpoint_ids", err)
		}
	}
	return existing, nil
}
