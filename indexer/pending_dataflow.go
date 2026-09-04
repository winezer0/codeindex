package indexer

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// annotatePendingDataflowProducers binds unresolved producer calls to persisted local values.
func annotatePendingDataflowProducers(result *basetypes.ExtractionResult) {
	if result == nil || len(result.PendingDataflowFacts) == 0 {
		return
	}
	nodes := make(map[string]*basetypes.Node, len(result.Nodes))
	for _, node := range result.Nodes {
		if node != nil {
			nodes[node.ID] = node
		}
	}
	for _, fact := range result.PendingDataflowFacts {
		if fact.Kind != basetypes.EdgeReturnsTo || fact.CalleeTarget == "" {
			continue
		}
		node := nodes[fact.TargetID]
		if node == nil {
			continue
		}
		if node.Meta == nil {
			node.Meta = make(map[string]any)
		}
		node.Meta[basetypes.MetaCalleeTarget] = fact.CalleeTarget
	}
}

// detachPreexistingDataflowEdges upgrades parser results that were written by
// an older or direct parser consumer before the indexer persistence boundary.
// Parser normalization remains untouched; the indexer removes only transient
// dataflow sources and carries their compact evidence into resolver phase 3.
func (idx *Indexer) detachPreexistingDataflowEdges(ctx context.Context) error {
	if idx == nil || idx.graph == nil {
		return nil
	}
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeArgOf,
		basetypes.EdgeReturnsTo,
		basetypes.EdgeValueFlow,
	} {
		seq, err := graph_store.ReadEdgesByKindStrict(ctx, idx.graph, kind)
		if err != nil {
			return err
		}
		for edge := range seq {
			if edge == nil || !basetypes.IsCanonicalUnresolvedTarget(edge.From) {
				continue
			}
			fact := basetypes.DataflowFactFromEdge(edge)
			idx.rescopePendingFact(&fact)
			removed, err := idx.graph.RemoveEdgesByKeyContext(ctx, []basetypes.EdgeKey{basetypes.EdgeKeyOf(edge)})
			if err != nil {
				return err
			}
			if removed > 0 {
				if err := idx.addPendingDataflowFacts(ctx, []basetypes.DataflowFact{fact}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (idx *Indexer) rescopePendingFact(fact *basetypes.DataflowFact) {
	if idx == nil || fact == nil {
		return
	}
	scopeID := basetypes.ToNodeFromID(fact.SourceKey).ScopeID
	if scopeID == "" {
		projectID := idx.projectIDForRelPath(fact.SourceFile)
		if resolved, err := idx.scopeIDForProject(projectID); err == nil {
			scopeID = resolved
		}
	}
	if scopeID == "" {
		return
	}
	if basetypes.ToNodeFromID(fact.SourceKey).ScopeID == "" {
		if scoped := basetypes.RescopeToNodeID(fact.SourceKey, scopeID); scoped != "" {
			fact.SourceKey = scoped
		}
	}
	if basetypes.ToNodeFromID(fact.TargetID).ScopeID == "" {
		if scoped := basetypes.RescopeToNodeID(fact.TargetID, scopeID); scoped != "" {
			fact.TargetID = scoped
		}
	}
}
