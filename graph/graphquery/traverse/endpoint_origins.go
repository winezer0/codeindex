package traverse

import (
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// filterTargetOriginGaps applies the original endpoint constraint to branch diagnostics.
// Unlocated evidence and exhausted budgets remain conservative query limitations.
func filterTargetOriginGaps(gaps []QueryGap, paths []Path, reverse bool, origins map[string][]string) []QueryGap {
	if len(origins) == 0 {
		return gaps
	}
	kept := gaps[:0]
	for _, gap := range gaps {
		if gapMatchesTargetOrigins(gap, paths, reverse, origins) {
			kept = append(kept, gap)
		}
	}
	return kept
}

// gapMatchesTargetOrigins uses native traversal prefixes, including rejected boundary evidence.
func gapMatchesTargetOrigins(gap QueryGap, paths []Path, reverse bool, origins map[string][]string) bool {
	if gap.Truncated || gap.Code == basetypes.GapValueContextBudget || gap.Code == basetypes.GapValueBindingBudget || len(gap.PrefixNodeIDs) == 0 {
		return true
	}
	prefix := Path{Nodes: slices.Clone(gap.PrefixNodeIDs)}
	if gap.BoundaryEdge != nil {
		prefix.Edges = []*basetypes.Edge{gap.BoundaryEdge}
		prefix.Nodes = append(prefix.Nodes, gap.BoundaryEdge.From, gap.BoundaryEdge.To)
	}
	if gap.Diagnostic != nil {
		prefix.Nodes = append(prefix.Nodes, gap.Diagnostic.NodeID)
	}
	// Forward prefixes that have not reached a constrained target cannot be excluded.
	if !reverse {
		prefix.Nodes = append(prefix.Nodes, gap.To)
	}
	if pathMatchesTargetOrigins(prefix, reverse, origins) {
		return true
	}
	// A retained native path can supply model invocation evidence absent from node IDs.
	for _, path := range paths {
		if gap.Diagnostic != nil && gap.Diagnostic.NodeID != "" && !slices.Contains(path.Nodes, gap.Diagnostic.NodeID) {
			continue
		}
		if len(gap.PrefixNodeIDs) == 1 && gap.BoundaryEdge != nil && !boundarySharesOriginBranch(gap.BoundaryEdge, path, gap.PrefixNodeIDs[0]) {
			continue
		}
		ordered := path.Nodes
		if reverse {
			ordered = slices.Clone(ordered)
			slices.Reverse(ordered)
		}
		if len(ordered) >= len(gap.PrefixNodeIDs) && slices.Equal(ordered[:len(gap.PrefixNodeIDs)], gap.PrefixNodeIDs) {
			return true
		}
	}
	// A bare shifted root provides no ownership evidence either way.
	return len(gap.PrefixNodeIDs) == 1 && gap.BoundaryEdge == nil && gap.Diagnostic == nil
}

// boundarySharesOriginBranch excludes other bindings to the same shifted root.
func boundarySharesOriginBranch(edge *basetypes.Edge, path Path, root string) bool {
	return edge.From != root && slices.Contains(path.Nodes, edge.From) ||
		edge.To != root && slices.Contains(path.Nodes, edge.To)
}

// pathMatchesTargetOrigins retains the evidence connection to a shifted query target.
// A shared downstream callable alone never proves an original endpoint was crossed.
func pathMatchesTargetOrigins(path Path, reverse bool, origins map[string][]string) bool {
	if len(path.Nodes) == 0 || len(origins) == 0 {
		return true
	}
	target := path.Nodes[len(path.Nodes)-1]
	if reverse {
		target = path.Nodes[0]
	}
	allowed, constrained := origins[target]
	if !constrained {
		return true
	}
	for _, origin := range allowed {
		if pathContainsOrigin(path, origin) {
			return true
		}
	}
	return false
}

// pathContainsOrigin accepts explicit path nodes or owned value-binding evidence.
func pathContainsOrigin(path Path, origin string) bool {
	if origin == "" {
		return false
	}
	for _, node := range path.Nodes {
		if node == origin {
			return true
		}
	}
	for _, edge := range path.Edges {
		if edge == nil {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.CallerCallable == origin {
			return true
		}
		if edge.Kind == basetypes.EdgeValueFlow && fact.CalleeTarget == origin &&
			fact.CallerCallable != "" && fact.CallSiteID != "" && fact.OccurrenceID != "" &&
			edge.Meta[basetypes.MetaContentModel] != nil && fact.HasReturnIndex {
			return true
		}
	}
	return false
}
