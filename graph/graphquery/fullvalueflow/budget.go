package fullvalueflow

import "github.com/winezer0/codeindex/graph/graphquery"

// boundedSeeds caps the actual batch lookup rather than only counting returned nodes.
func boundedSeeds(ids []string, limit int) ([]string, bool) {
	seen := map[string]bool{}
	var result []string
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		if len(result) >= limit {
			return result, true
		}
		seen[id] = true
		result = append(result, id)
	}
	return result, false
}

// truncate records the exact exhausted budget without replacing earlier diagnostics.
func (c *candidateCollector) truncate(reason string) {
	c.truncated = true
	if !contains(c.reasons, reason) {
		c.reasons = append(c.reasons, reason)
	}
}

// admitNode bounds unique graph lookups across seeds and dependency traversal.
func (c *candidateCollector) admitNode(id string) bool {
	if c.seenNodes[id] {
		return true
	}
	if len(c.seenNodes) >= c.maxNodes {
		c.truncate(graphquery.TruncationMaxNodes)
		return false
	}
	c.seenNodes[id] = true
	return true
}

// admitFanout counts each eligible callable once per expanded endpoint.
func (c *candidateCollector) admitFanout(endpoint, id string) bool {
	neighbors := c.fanout[endpoint]
	if neighbors[id] {
		return true
	}
	if len(neighbors) >= c.maxFanout {
		c.truncate(graphquery.TruncationMaxFanout)
		return false
	}
	if neighbors == nil {
		neighbors = map[string]bool{}
		c.fanout[endpoint] = neighbors
	}
	neighbors[id] = true
	return true
}
