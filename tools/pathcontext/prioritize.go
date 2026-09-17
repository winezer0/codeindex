package pathcontext

import toolscontract "github.com/winezer0/codeindex/tools/toolscontract"

func prioritizedNodeIDs(flow toolscontract.FlowPathResult, sourceIDs, sinkIDs []string) []string {
	result := make([]string, 0)
	seen := make(map[string]struct{})
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	for _, id := range sourceIDs {
		add(id)
	}
	for _, id := range sinkIDs {
		add(id)
	}
	for _, path := range flow.Paths {
		if len(path.NodeIDs) > 0 {
			add(path.NodeIDs[0])
			add(path.NodeIDs[len(path.NodeIDs)-1])
		}
	}
	for _, path := range flow.PotentialPaths {
		if path.BoundaryEdge != nil {
			add(path.BoundaryEdge.From)
		}
	}
	for _, gap := range flow.Gaps {
		add(gap.BreakpointNodeID)
	}
	for _, path := range flow.Paths {
		for _, id := range path.NodeIDs {
			add(id)
		}
	}
	for _, path := range flow.PotentialPaths {
		for _, id := range path.PrefixNodes {
			add(id)
		}
	}
	return result
}

func nodeRelations(flow toolscontract.FlowPathResult, sourceIDs, sinkIDs []string) map[string][]string {
	result := make(map[string][]string)
	add := func(id, relation string) {
		if id != "" {
			result[id] = appendUnique(result[id], relation)
		}
	}
	for _, id := range sourceIDs {
		add(id, "source")
	}
	for _, id := range sinkIDs {
		add(id, "sink")
	}
	for _, path := range flow.Paths {
		if len(path.NodeIDs) > 0 {
			add(path.NodeIDs[0], "source")
			add(path.NodeIDs[len(path.NodeIDs)-1], "sink")
		}
		for _, id := range path.NodeIDs {
			add(id, "path")
		}
	}
	for _, path := range flow.PotentialPaths {
		if path.BoundaryEdge != nil {
			add(path.BoundaryEdge.From, "boundary")
		}
		for _, id := range path.PrefixNodes {
			add(id, "potential_path")
		}
	}
	for _, gap := range flow.Gaps {
		add(gap.BreakpointNodeID, "boundary")
	}
	return result
}

func appendUnique(values []string, additions ...string) []string {
	seen := make(map[string]struct{}, len(values)+len(additions))
	for _, value := range values {
		seen[value] = struct{}{}
	}
	for _, value := range additions {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	return values
}
