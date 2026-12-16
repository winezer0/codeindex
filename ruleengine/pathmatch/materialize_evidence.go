package pathmatch

import (
	"slices"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// pathBounds reads source-to-target order, including reverse neighborhood results.
func pathBounds(path toolscontract.GraphPath) (string, string) {
	if len(path.NodeIDs) > 0 {
		return path.NodeIDs[0], path.NodeIDs[len(path.NodeIDs)-1]
	}
	if len(path.Edges) > 0 {
		return path.Edges[0].From, path.Edges[len(path.Edges)-1].To
	}
	return "", ""
}

// slotsAllowPath separates same-ID contexts only when boundary edges explicitly prove a slot.
func slotsAllowPath(path toolscontract.GraphPath, source, sink Endpoint) bool {
	for _, edge := range path.Edges {
		if edge.From == source.ID && edge.Kind == basetypes.EdgeReturnsTo && edge.HasReturnPosition && len(source.ReturnIndexes) > 0 && !slices.Contains(source.ReturnIndexes, edge.ReturnPosition) {
			return false
		}
		if edge.To == sink.ID && edge.Kind == basetypes.EdgeArgOf && edge.HasArgIndex && len(sink.ArgumentIndexes) > 0 && !slices.Contains(sink.ArgumentIndexes, edge.ArgIndex) {
			return false
		}
	}
	return true
}

// materializeCandidate detaches only nodes used by the path and its external-source prefix.
func materializeCandidate(path toolscontract.GraphPath, source Endpoint, nodes map[string]*toolscontract.NodeInfo, gaps []toolscontract.Gap, current *rule.Rule) Candidate {
	result := Candidate{SourceIndex: -1, SinkIndex: -1, RootID: source.RootID, Path: toolscontract.CloneGraphPath(path), Nodes: make(map[string]*toolscontract.NodeInfo)}
	if len(result.Path.NodeIDs) == 0 {
		result.Path.NodeIDs = edgeNodeIDs(result.Path.Edges)
	}
	if result.RootID == "" {
		result.RootID = source.ID
	}
	var prefix []toolscontract.EdgeInfo
	for _, edge := range source.Prefix {
		if edge != nil {
			prefix = append(prefix, toolscontract.CloneEdgeInfo(*edge))
		}
	}
	if len(prefix) > 0 {
		result.Path.Edges = append(prefix, result.Path.Edges...)
		ids := edgeNodeIDs(prefix)
		if len(result.Path.NodeIDs) > 0 && ids[len(ids)-1] == result.Path.NodeIDs[0] {
			ids = ids[:len(ids)-1]
		}
		result.Path.NodeIDs = append(ids, result.Path.NodeIDs...)
	}
	add := func(id string) {
		if node := nodes[id]; node != nil && result.Nodes[id] == nil {
			copy := toolscontract.CloneNodeInfo(*node)
			result.Nodes[id] = &copy
		}
	}
	for _, id := range result.Path.NodeIDs {
		add(id)
	}
	edges := make([]*toolscontract.EdgeInfo, len(result.Path.Edges))
	for index := range result.Path.Edges {
		edge := &result.Path.Edges[index]
		edges[index] = edge
		add(edge.From)
		add(edge.To)
	}
	for _, gap := range gaps {
		result.Gaps = append(result.Gaps, toolscontract.CloneFlowGap(gap))
	}
	annotation := AnnotationRequest{Edges: edges, Nodes: result.Nodes}
	if current != nil {
		annotation.Sanitizers, annotation.Gadgets = current.Sanitizers, current.Gadgets
	}
	result.Annotation = AnnotatePath(annotation)
	return result
}

// edgeNodeIDs retains ordered endpoints without manufacturing links across discontinuities.
func edgeNodeIDs(edges []toolscontract.EdgeInfo) []string {
	var ids []string
	for _, edge := range edges {
		if len(ids) == 0 || ids[len(ids)-1] != edge.From {
			ids = append(ids, edge.From)
		}
		ids = append(ids, edge.To)
	}
	return ids
}

// pairGaps selects only diagnostics explicitly associated with the requested pair.
func pairGaps(result PairResult, from, to string) []toolscontract.Gap {
	var ids []string
	for _, pair := range result.Pairs {
		if pair.SourceID == from && pair.TargetID == to {
			ids = append(ids, pair.GapIDs...)
		}
	}
	return selectedGaps(result.Gaps, ids)
}

// rootGaps keeps neighboring roots' diagnostics from leaking into each candidate.
func rootGaps(result NeighborhoodResult, root string) []toolscontract.Gap {
	var ids []string
	for _, item := range result.Roots {
		if item.RootID == root {
			ids = append(ids, item.GapIDs...)
		}
	}
	return selectedGaps(result.Gaps, ids)
}

// neighborhoodPathGaps keeps unknown-entry diagnostics on their originating reverse branch.
func neighborhoodPathGaps(gaps []toolscontract.Gap, path toolscontract.GraphPath) []toolscontract.Gap {
	var result []toolscontract.Gap
	for _, gap := range gaps {
		if len(gap.PrefixNodeIDs) > 0 && len(path.NodeIDs) > 0 && gap.From == path.NodeIDs[len(path.NodeIDs)-1] {
			prefix := slices.Clone(gap.PrefixNodeIDs)
			slices.Reverse(prefix)
			if len(prefix) > len(path.NodeIDs) || !slices.Equal(prefix, path.NodeIDs[len(path.NodeIDs)-len(prefix):]) {
				continue
			}
		}
		result = append(result, gap)
	}
	return result
}

// selectedGaps preserves native diagnostic order and leaves unassociated gaps in the query result.
func selectedGaps(gaps []toolscontract.Gap, ids []string) []toolscontract.Gap {
	var selected []toolscontract.Gap
	for _, gap := range gaps {
		if slices.Contains(ids, gap.ID) {
			selected = append(selected, gap)
		}
	}
	return selected
}
