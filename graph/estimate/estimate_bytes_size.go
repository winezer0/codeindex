package estimate

import (
	"github.com/winezer0/parser/basetypes"
)

// edgeStructOverhead is the fixed memory overhead per edge (in bytes).
// Includes: two string pointers, edge type, file path, line number, and other base fields;
// also amortises the slice header and map bucket overhead for both outgoing and incoming edge collections.
// Each edge is stored once but is referenced from both the source node's outgoing edge list and the target node's incoming edge list,
// so the overall amortised cost is roughly 2× the slice element plus map bucket overhead.
const edgeStructOverhead = 144

// nodeStructOverhead is the fixed memory overhead per node (in bytes).
// Includes the node struct header and the amortised reference overhead of four secondary indices (repo/file/name/qualified-name) within the shard.
// 4 map groups, each amortised to ~24 bytes (bucket + slice element), totalling ~100 bytes.
// Calibrated against a ~50k-node repo via runtime.ReadMemStats; estimation error stays within 10%.
const nodeStructOverhead = 240

// EdgeBytes estimates the memory bytes occupied by a single Edge.
func EdgeBytes(e *basetypes.Edge) uint64 {
	if e == nil {
		return 0
	}
	// Accumulate the struct's base overhead plus the actual length of each string field.
	b := uint64(edgeStructOverhead)
	b += uint64(len(e.From) + len(e.To) + len(e.Kind) + len(e.SourceFile))
	return b
}

// NodeBytes estimates the memory occupancy of a single graph.Node.
func NodeBytes(n *basetypes.Node) uint64 {
	if n == nil {
		return 0
	}
	b := uint64(nodeStructOverhead)
	b += uint64(len(n.ID) + len(n.Name) + len(n.QualName) + len(n.FilePath) + len(n.Language) + len(n.PkgName))
	b += MetaBytes(n.Meta)
	return b
}

// MetaBytes estimates the memory bytes occupied by a node's metadata map (Node.Meta).
// Accurately accounts for the types actually used in the project: string, bool, numeric, nested map, and string slice.
// For uncommon or unknown types, a conservative fixed fallback is used instead of recursive reflection parsing.
func MetaBytes(m map[string]any) uint64 {
	if m == nil {
		return 0
	}
	// map header + bucket amortisation for small maps.
	b := uint64(48 + 8*len(m))
	for k, v := range m {
		b += uint64(len(k)) + 16 // key entry overhead
		switch val := v.(type) {
		case string:
			b += uint64(len(val)) + 16
		case bool:
			b += 1 + 16
		case int, int32, int64, uint, uint32, uint64, float32, float64:
			b += 8 + 16
		case []string:
			b += 24 // slice header
			for _, s := range val {
				b += uint64(len(s)) + 16
			}
		case map[string]any:
			b += MetaBytes(val)
		default:
			b += 32 // unknown — leave a sensible estimate
		}
	}
	return b
}
