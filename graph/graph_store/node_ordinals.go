package graph_store

import (
	"context"
	"errors"
	"maps"
	"math"
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// NodeOrdinalScope binds ordinal rows to an index instance and its current snapshot.
type NodeOrdinalScope struct {
	Namespace string
	Snapshot  string
}

// NodeOrdinalReader reads node mappings and their scope from one graph view.
// Missing values are represented by zero ordinals or empty canonical IDs.
type NodeOrdinalReader interface {
	NodeOrdinalsContext(context.Context, []string) (NodeOrdinalScope, []int64, error)
	NodeIDsByOrdinalContext(context.Context, []int64) (NodeOrdinalScope, []string, error)
}

// ErrNodeOrdinalExhausted indicates that an index cannot issue another node ordinal.
var ErrNodeOrdinalExhausted = errors.New("node ordinal exhausted")

// NodeOrdinals maintains the bidirectional node index and its high watermark.
// The owner synchronizes mutations with graph writes and snapshot publication.
// The zero value is ready for use.
type NodeOrdinals struct {
	high      int64
	byID      map[string]int64
	byOrdinal map[int64]string
}

// Add allocates ordinals only for historical node identifiers.
// Exhaustion leaves the entire batch unchanged.
func (n *NodeOrdinals) Add(ids []string) error {
	if len(ids) == 1 {
		id := ids[0]
		if !ordinalNodeID(id) || n.byID[id] != 0 {
			return nil
		}
		if n.high == math.MaxInt64 {
			return ErrNodeOrdinalExhausted
		}
		n.initialize(1)
		n.assign(id)
		return nil
	}
	missing := make(map[string]struct{})
	for _, id := range ids {
		if ordinalNodeID(id) && n.byID[id] == 0 {
			missing[id] = struct{}{}
		}
	}
	if int64(len(missing)) > math.MaxInt64-n.high {
		return ErrNodeOrdinalExhausted
	}
	if len(missing) == 0 {
		return nil
	}
	n.initialize(len(missing))
	for _, id := range slices.Sorted(maps.Keys(missing)) {
		n.assign(id)
	}
	return nil
}

// ordinalNodeID keeps compact native identities outside the historical registry.
func ordinalNodeID(id string) bool {
	_, err := basetypes.ParseNativeID(id)
	return id != "" && err != nil
}

func (n *NodeOrdinals) initialize(capacity int) {
	if n.byID == nil {
		n.byID = make(map[string]int64, capacity)
		n.byOrdinal = make(map[int64]string, capacity)
	}
}

func (n *NodeOrdinals) assign(id string) {
	n.high++
	n.byID[id] = n.high
	n.byOrdinal[n.high] = id
}

// Remove invalidates an ordinal without allowing its reuse.
func (n *NodeOrdinals) Remove(id string) {
	delete(n.byOrdinal, n.byID[id])
	delete(n.byID, id)
}

// Ordinal returns the live ordinal, or zero for an absent node.
func (n *NodeOrdinals) Ordinal(id string) int64 { return n.byID[id] }

// ID returns the live canonical node ID, or an empty string if absent.
func (n *NodeOrdinals) ID(ordinal int64) string { return n.byOrdinal[ordinal] }

// Clone copies the active mappings and preserves the allocation watermark.
func (n *NodeOrdinals) Clone() NodeOrdinals {
	return NodeOrdinals{high: n.high, byID: maps.Clone(n.byID), byOrdinal: maps.Clone(n.byOrdinal)}
}

// Reconcile prepares the destination ordinal state for a replacement graph.
// Surviving IDs keep their destination ordinals regardless of staging order.
func (n *NodeOrdinals) Reconcile(ids []string) (NodeOrdinals, error) {
	result := NodeOrdinals{
		high:      n.high,
		byID:      make(map[string]int64, len(n.byID)),
		byOrdinal: make(map[int64]string, len(n.byID)),
	}
	for _, id := range ids {
		if ordinal := n.Ordinal(id); ordinal != 0 {
			result.byID[id] = ordinal
			result.byOrdinal[ordinal] = id
		}
	}
	if err := result.Add(ids); err != nil {
		return NodeOrdinals{}, err
	}
	return result, nil
}
