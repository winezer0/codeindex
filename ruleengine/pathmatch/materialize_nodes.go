package pathmatch

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

// materializationNodes reuses query evidence and batches absent nodes once under the same snapshot.
func materializationNodes(ctx context.Context, source NodeSource, evidence toolscontract.FlowEvidence, endpoints []Endpoint) (map[string]*toolscontract.NodeInfo, []string, error) {
	if ctx == nil {
		return nil, nil, errors.New(contextRequired)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if evidence.SnapshotIdentity == "" {
		return nil, nil, toolscontract.ErrRevisionMismatch
	}
	nodes := make(map[string]*toolscontract.NodeInfo)
	for _, node := range evidence.Nodes {
		copy := toolscontract.CloneNodeInfo(node)
		nodes[node.ID] = &copy
	}
	var ids []string
	seen := make(map[string]bool)
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, path := range evidence.Paths {
		for _, id := range path.NodeIDs {
			add(id)
		}
		for _, edge := range path.Edges {
			add(edge.From)
			add(edge.To)
		}
	}
	for _, endpoint := range endpoints {
		if len(evidence.Paths) > 0 && !seen[endpoint.ID] {
			continue
		}
		add(endpoint.ID)
		for _, node := range []*toolscontract.NodeInfo{endpoint.Node, endpoint.Owner} {
			if node != nil && nodes[node.ID] == nil {
				copy := toolscontract.CloneNodeInfo(*node)
				nodes[node.ID] = &copy
			}
		}
		for _, edge := range endpoint.Prefix {
			if edge != nil {
				add(edge.From)
				add(edge.To)
			}
		}
	}
	missing := missingNodes(ids, nodes)
	if len(missing) == 0 {
		return nodes, nil, nil
	}
	if source == nil {
		return nodes, missing, errors.New(materializationSourceRequired)
	}
	read, err := source.GetNodes(ctx, toolscontract.NodeBatchRequest{IDs: missing, ExpectedSnapshotIdentity: evidence.SnapshotIdentity})
	if read.SnapshotIdentity != evidence.SnapshotIdentity {
		return nil, missing, errors.Join(err, toolscontract.ErrRevisionMismatch)
	}
	wanted := make(map[string]bool, len(missing))
	for _, id := range missing {
		wanted[id] = true
	}
	for _, node := range read.Nodes {
		if wanted[node.ID] {
			copy := toolscontract.CloneNodeInfo(node)
			nodes[node.ID] = &copy
		}
	}
	missing = missingNodes(ids, nodes)
	if len(missing) > 0 {
		err = errors.Join(err, errors.New(materializationIncomplete))
	}
	return nodes, missing, err
}

// missingNodes preserves query order rather than depending on map iteration.
func missingNodes(ids []string, nodes map[string]*toolscontract.NodeInfo) []string {
	var missing []string
	for _, id := range ids {
		if nodes[id] == nil {
			missing = append(missing, id)
		}
	}
	return missing
}
