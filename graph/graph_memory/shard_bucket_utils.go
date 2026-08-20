package graph_memory

import (
	"github.com/winezer0/parser/basetypes"
)

// addNodeToBucket writes a node into the group bucket, guaranteeing idempotency.
// Logic: if a node with the given ID already exists, overwrite the existing data in
// place; otherwise append it to the end of the list. Updates the position index
// synchronously to record the node's position.
func addNodeToBucket(bucket map[string][]*basetypes.Node, idx map[string]map[string]int, key, id string, n *basetypes.Node) {
	// Consult the position index first to check whether the node already exists
	if inner, ok := idx[key]; ok {
		if pos, exists := inner[id]; exists {
			// Node already exists; overwrite the data at its existing position
			bucket[key][pos] = n
			return
		}
	}

	// Node does not exist; append to the tail of the list
	pos := len(bucket[key])
	bucket[key] = append(bucket[key], n)

	// Initialize / update the position index
	inner, ok := idx[key]
	if !ok {
		inner = make(map[string]int)
		idx[key] = inner
	}
	inner[id] = pos
}

// removeNodeFromBucket removes the specified node from the group bucket using the
// swap-with-last method. After the swap, updates the index position of the node that
// was moved into the current position. Returns immediately if the target node does not
// exist. When all nodes in a bucket have been removed, the bucket and its auxiliary
// index are cleaned up to release memory.
func removeNodeFromBucket(bucket map[string][]*basetypes.Node, idx map[string]map[string]int, key, id string) {
	// No index entry for this bucket; return immediately
	inner, ok := idx[key]
	if !ok {
		return
	}
	// Target node does not exist; return immediately
	pos, exists := inner[id]
	if !exists {
		return
	}

	slice := bucket[key]
	lastIdx := len(slice) - 1

	// Target position is not the tail: swap the last element into the current
	// position and update its index
	if pos != lastIdx {
		swappedNode := slice[lastIdx]
		slice[pos] = swappedNode
		inner[swappedNode.ID] = pos
	}

	// Truncate the slice, removing the former tail element (i.e. the target node)
	slice = slice[:lastIdx]
	// Delete the index entry for the current node
	delete(inner, id)

	// Current bucket has no remaining nodes: clean up the bucket index and data container
	if len(inner) == 0 {
		delete(idx, key)
		delete(bucket, key)
	} else {
		bucket[key] = slice
	}
}

// addEdgeToBucket appends edge e into bucket[key]. If the logical identity (edgeKey)
// already exists, the slot is overwritten in place.
// Returns:
//
//	inserted:   whether this was a new insertion (true = new, false = overwrite)
//	originChanged: when overwriting in place, whether the new edge's Origin differs
//	               from the old edge's Origin (i.e. provenance upgrade)
//
// keys: a parallel slice recording the edgeKey hash at each position's insertion time,
//
//	so removeEdgeFromBucket can use it directly without recomputing keyOf on a
//	possibly-mutated Edge.
//
// Purpose of originChanged: exposes the "provenance upgrade on re-add" path rather than
// the in-place mutation path; the logical key is unchanged, the slot is reused, but the
// edge's identity has changed. AddEdge feeds this signal into the graph-level identity
// revision counter, making the re-add path as observable as explicit SetEdgeProvenance calls.
func addEdgeToBucket(
	bucket map[string][]*basetypes.Edge,
	keys map[string][]basetypes.EdgeHash,
	idx map[string]map[basetypes.EdgeHash]int,
	key string,
	e *basetypes.Edge,
) (inserted, originChanged bool) {
	// Compute the logical hash for the current edge (edgeKey -> edgeHash)
	h := basetypes.HashEdgeKey(basetypes.EdgeKeyOf(e))

	// 1. Index already exists -> check for a match
	if inner, ok := idx[key]; ok {
		if pos, exists := inner[h]; exists {
			// Match: replace the edge while preserving a Via discovered by an
			// earlier producer when the incoming edge does not carry one.
			old := bucket[key][pos]
			basetypes.MergeEdgeVia(old, e)
			// Only flag originChanged when the old edge is non-nil, is not the same
			// object as the new edge, and has a different Origin
			originChanged = old != nil && old != e && old.Origin != e.Origin
			bucket[key][pos] = e
			// keys[key][pos] needs no update: the logical key is unchanged, so the hash is unchanged
			return false, originChanged
		}
	}

	// 2. No match: append to tail
	pos := len(bucket[key])
	bucket[key] = append(bucket[key], e) // append edge
	keys[key] = append(keys[key], h)     // record hash synchronously (for use during deletion)

	// Ensure the index exists and write the new position
	inner, ok := idx[key]
	if !ok {
		inner = make(map[basetypes.EdgeHash]int)
		idx[key] = inner
	}
	inner[h] = pos

	return true, false
}

// removeEdgeFromBucket removes the edge with the given hash using swap-with-last,
// maintaining the auxiliary index and hash record. Returns false if the target edge
// does not exist; returns true on successful removal.
// Important: when swapping elements, the original insertion-time hash MUST be used —
// do not recompute it on the fly.
// Reason: the resolution pipeline may mutate the edge's target node, so a live hash
// recomputation would not match the historical index, causing an out-of-bounds crash.
func removeEdgeFromBucket(bucket map[string][]*basetypes.Edge, keys map[string][]basetypes.EdgeHash, idx map[string]map[basetypes.EdgeHash]int, key string, k basetypes.EdgeHash) bool {
	// No index data for this bucket; return immediately
	inner, ok := idx[key]
	if !ok {
		return false
	}
	// Target edge hash does not exist; return immediately
	pos, exists := inner[k]
	if !exists {
		return false
	}

	slice := bucket[key]
	keySlice := keys[key]
	lastIdx := len(slice) - 1

	// Target position is not the tail: swap the last element into the current
	// position and update the corresponding index and hash record
	if pos != lastIdx {
		slice[pos] = slice[lastIdx]
		// Read the original stored hash at this position rather than recomputing it live
		swappedKey := keySlice[lastIdx]
		keySlice[pos] = swappedKey
		inner[swappedKey] = pos
	}

	// Truncate the slice, removing the former tail (completing the deletion)
	slice = slice[:lastIdx]
	keySlice = keySlice[:lastIdx]
	// Clean up the index entry for the current edge
	delete(inner, k)

	// Bucket data fully cleaned; delete the entire bucket container to release memory
	if len(inner) == 0 {
		delete(idx, key)
		delete(bucket, key)
		delete(keys, key)
	} else {
		bucket[key] = slice
		keys[key] = keySlice
	}

	return true
}
