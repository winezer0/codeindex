package graph_store

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// ResolvedTargetWriter is the optional backend capability for making a
// resolved target node and retargeting one edge in one mutation boundary.
type ResolvedTargetWriter interface {
	EnsureResolvedTargetAndRetargetEdgeContext(context.Context, *basetypes.Node, *basetypes.Edge) (bool, error)
}

// NewEdgeReindex captures the complete edge identity before the caller mutates the edge.
func NewEdgeReindex(edge *basetypes.Edge, oldKey basetypes.EdgeKey) EdgeReindex {
	return EdgeReindex{Edge: edge, OldKey: &oldKey, Original: edge}
}

// RetargetEdge updates a resolver working edge and captures its previous identity.
func RetargetEdge(edge *basetypes.Edge, newTo string) (EdgeReindex, bool) {
	if edge == nil || newTo == "" || edge.To == newTo {
		return EdgeReindex{}, false
	}
	oldKey := basetypes.EdgeKeyOf(edge)
	edge.SetTargetID(newTo)
	synchronizeRetargetState(edge, newTo)
	return EdgeReindex{Edge: edge, OldKey: &oldKey, Original: edge}, true
}

// RetargetUnresolvedEdge preserves the facts required to interpret a virtual edge target.
func RetargetUnresolvedEdge(edge *basetypes.Edge, target basetypes.ToNode) (EdgeReindex, bool) {
	if edge == nil || target.IsResolved || target.NodeKind == "" {
		return EdgeReindex{}, false
	}
	newTo := target.ToNodeID()
	if current, unresolved := edge.UnresolvedTargetInfo(); unresolved && current.ID == newTo {
		return EdgeReindex{}, false
	}
	oldKey := basetypes.EdgeKeyOf(edge)
	target.ID = newTo
	edge.SetTarget(target)
	synchronizeRetargetState(edge, newTo)
	return NewEdgeReindex(edge, oldKey), true
}

// PrepareRetargetEdge builds an independent target replacement without mutating the source edge.
func PrepareRetargetEdge(edge *basetypes.Edge, newTo string) (EdgeReindex, bool) {
	if edge == nil || newTo == "" || edge.To == newTo {
		return EdgeReindex{}, false
	}
	oldKey := basetypes.EdgeKeyOf(edge)
	replacement := graphcopy.CloneEdge(edge)
	replacement.SetTargetID(newTo)
	synchronizeRetargetState(replacement, newTo)
	return EdgeReindex{Edge: replacement, OldKey: &oldKey, Original: edge}, true
}

// PrepareResolvedTarget validates a native node identity and stages the endpoint change.
// Legacy synthetic nodes still derive their identity from their current fields.
func PrepareResolvedTarget(node *basetypes.Node, edge *basetypes.Edge) (EdgeReindex, bool, error) {
	if IsScopedNativeNode(node) {
		if err := ValidatePersistedNode(node); err != nil {
			return EdgeReindex{}, false, err
		}
	} else {
		node.InitNodeID()
	}
	reindex, changed := PrepareRetargetEdge(edge, node.ID)
	if changed {
		if reindex.Edge.ResolutionState != basetypes.ResolutionExternal {
			reindex.Edge.ResolutionState = basetypes.ResolutionResolved
		}
		if reindex.Edge.Origin == basetypes.OriginASTInferredFallback {
			reindex.Edge.Origin = basetypes.OriginASTInferred
		}
	}
	return reindex, changed, nil
}

// synchronizeRetargetState keeps the persisted state aligned with a canonical
// endpoint replacement while preserving explicit external and gap states.
func synchronizeRetargetState(edge *basetypes.Edge, newTo string) {
	if edge == nil {
		return
	}
	if _, unresolved := edge.UnresolvedTargetInfo(); unresolved {
		if edge.ResolutionState != basetypes.ResolutionAmbiguous && edge.ResolutionState != basetypes.ResolutionMissing {
			edge.ResolutionState = basetypes.ResolutionUnresolved
		}
		return
	}
	_, nativeErr := basetypes.ParseNativeID(newTo)
	if nativeErr == nil || basetypes.IsResolvedTarget(newTo) {
		if edge.ResolutionState != basetypes.ResolutionExternal {
			edge.ResolutionState = basetypes.ResolutionResolved
		}
		return
	}
}

// RetargetEdgeWithOrigin builds an independent target and provenance replacement.
func RetargetEdgeWithOrigin(edge *basetypes.Edge, newTo, origin string) (EdgeReindex, bool) {
	reindex, changed := PrepareRetargetEdge(edge, newTo)
	if !changed {
		return EdgeReindex{}, false
	}
	reindex.Edge.Origin = origin
	return reindex, true
}

// RewriteEdgeTarget atomically expresses single-edge target modification and storage reindexing.
func RewriteEdgeTarget(ctx context.Context, store MutationWriter, edge *basetypes.Edge, newTo string) (bool, error) {
	if edge == nil {
		return false, nil
	}
	reindex, changed := PrepareRetargetEdge(edge, newTo)
	if !changed || store == nil {
		return false, nil
	}
	return applyRetarget(ctx, store, edge, reindex)
}

func applyRetarget(ctx context.Context, store MutationWriter, edge *basetypes.Edge, reindex EdgeReindex) (bool, error) {
	if err := store.ReindexEdgesContext(ctx, []EdgeReindex{reindex}); err != nil {
		return false, err
	}
	*edge = *graphcopy.CloneEdge(reindex.Edge)
	return true, nil
}

// EnsureResolvedTargetAndRetargetEdge persists a resolved target before
// changing the edge. Backends with the optional capability perform both
// changes transactionally; the fallback preserves the same ordering and
// rollback semantics for other graph implementations.
func EnsureResolvedTargetAndRetargetEdge(ctx context.Context, store ContextGraphWriter, node *basetypes.Node, edge *basetypes.Edge) (bool, error) {
	if node == nil || edge == nil || store == nil {
		return false, nil
	}
	if writer, ok := store.(ResolvedTargetWriter); ok {
		return writer.EnsureResolvedTargetAndRetargetEdgeContext(ctx, node, edge)
	}
	reindex, changed, err := PrepareResolvedTarget(node, edge)
	if err != nil {
		return false, err
	}
	existing, err := ReadNodeStrict(ctx, store, node.ID)
	if err != nil {
		return false, err
	}
	if existing == nil {
		if err := store.AddNodeContext(ctx, node); err != nil {
			return false, err
		}
	} else if err := CheckNativeNodeReplacement(existing, node); err != nil {
		return false, err
	}
	if !changed {
		return false, nil
	}
	changed, err = applyRetarget(ctx, store, edge, reindex)
	if err != nil && existing == nil {
		_, _, cleanupErr := store.RemoveNodesByIDContext(context.WithoutCancel(ctx), []string{node.ID})
		if cleanupErr != nil {
			return false, errors.Join(err, fmt.Errorf("rollback resolved target node: %w", cleanupErr))
		}
	}
	return changed, err
}
