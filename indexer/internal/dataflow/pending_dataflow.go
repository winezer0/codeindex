package dataflow

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/parser/basetypes"
)

// ScopeOptions supplies the callbacks required to recover a missing fact scope.
type ScopeOptions struct {
	ProjectIDForFile  func(string) string
	ScopeIDForProject func(string) (string, error)
}

// RescopePendingFact fills missing local scopes without changing external targets.
func RescopePendingFact(fact *basetypes.DataflowFact, options ScopeOptions) {
	if fact == nil {
		return
	}
	source, _ := fact.UnresolvedSourceInfo()
	scopeID := source.ScopeID
	if scopeID == "" && options.ProjectIDForFile != nil && options.ScopeIDForProject != nil {
		if projectID := options.ProjectIDForFile(fact.SourceFile); projectID != "" {
			if resolved, err := options.ScopeIDForProject(projectID); err == nil {
				scopeID = resolved
			}
		}
	}
	if scopeID == "" {
		return
	}
	if source.ScopeID == "" {
		fact.RescopeSource(scopeID)
	}
	target := basetypes.Edge{To: fact.TargetID, UnresolvedTarget: fact.UnresolvedTarget}
	if target.TargetIdentity().ScopeID == "" {
		target.RescopeTarget(scopeID)
		fact.TargetID, fact.UnresolvedTarget = target.To, target.UnresolvedTarget
	}
}

// AnnotatePendingDataflowProducers binds unresolved producer calls to persisted local values.
func AnnotatePendingDataflowProducers(result *basetypes.ExtractionResult) {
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

// DetachPreexistingDataflowEdges upgrades parser results that were written by
// an older or direct parser consumer before the indexer persistence boundary.
// Parser normalization remains untouched; the indexer removes only transient
// dataflow sources and carries their compact evidence into resolver phase 3.
func DetachPreexistingDataflowEdges(ctx context.Context, graph graph_store.ContextGraphWriter, store resolverpipeline.PendingDataflowStore, rescope func(*basetypes.DataflowFact)) error {
	if graph == nil {
		return nil
	}
	for _, kind := range []basetypes.EdgeKind{
		basetypes.EdgeArgOf,
		basetypes.EdgeReturnsTo,
		basetypes.EdgeValueFlow,
	} {
		seq, err := graph_store.ReadEdgesByKindStrict(ctx, graph, kind)
		if err != nil {
			return err
		}
		for edge := range seq {
			if _, unresolved := edge.UnresolvedSourceInfo(); !unresolved {
				continue
			}
			if store == nil {
				return errors.New("pending dataflow store is unavailable")
			}
			fact := basetypes.DataflowFactFromEdge(edge)
			if rescope != nil {
				rescope(&fact)
			}
			// Keep the original edge readable until the pending store accepts its evidence.
			if err := store.Append(ctx, []basetypes.DataflowFact{fact}); err != nil {
				return err
			}
			if _, err := graph.RemoveEdgesByKeyContext(ctx, []basetypes.EdgeKey{basetypes.EdgeKeyOf(edge)}); err != nil {
				return err
			}
		}
	}
	return nil
}
