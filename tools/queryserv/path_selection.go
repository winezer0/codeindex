package queryserv

import (
	"context"
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// selectFlowPaths attaches a view without changing original outcomes, evidence or budgets.
func (s *Service) selectFlowPaths(ctx context.Context, evidence *toolscontract.FlowEvidence, scheme chaindedup.QueryScheme) error {
	if scheme == "" {
		return nil
	}
	if !scheme.Valid() {
		return fmt.Errorf("%w: %q", chaindedup.ErrUnsupportedPolicy, scheme)
	}
	nodes := make(map[string]toolscontract.NodeInfo, len(evidence.Nodes))
	for _, node := range evidence.Nodes {
		nodes[node.ID] = node
	}
	inputs := make([]chaindedup.QueryCandidate, len(evidence.Paths))
	for index, path := range evidence.Paths {
		chain, err := toolscontract.ChainFromPath(path)
		if err != nil {
			return err
		}
		if scheme == chaindedup.QueryFunctionFlow || scheme == chaindedup.QueryNearbyLine {
			facts, err := s.QueryChainFacts(ctx, toolscontract.ChainFactsRequest{Path: path, ExpectedSnapshotIdentity: evidence.SnapshotIdentity})
			if err != nil {
				return err
			}
			chain = facts.Chain
		}
		group := fmt.Sprintf("%q:%q:%q:%q", evidence.SnapshotIdentity, evidence.Profile, path.Classification, path.State)
		candidate := chaindedup.Candidate{Nodes: path.NodeIDs, GroupKey: group, Chain: chain, Confidence: path.Confidence, State: path.State, PathLength: len(path.Edges), StableKey: path.ID}
		for _, edge := range chain.Edges {
			candidate.Relations = append(candidate.Relations, chaindedup.Relation{Identity: edge.Identity})
		}
		var root toolscontract.NodeInfo
		if len(path.NodeIDs) > 0 {
			root = nodes[path.NodeIDs[0]]
		}
		inputs[index] = chaindedup.QueryCandidate{Candidate: candidate, Entry: toolscontract.EntryFromPath(path, root, group, path.ID), Incomplete: path.Truncated}
	}
	groups, err := chaindedup.DeduplicateChains(inputs, chaindedup.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	evidence.PathSelection = make([]toolscontract.SelectedFlowPath, len(groups))
	for index, group := range groups {
		selected := toolscontract.SelectedFlowPath{PathID: evidence.Paths[group.Primary].ID}
		selected.SinkLineMin, selected.SinkLineMax = group.SinkLineMin, group.SinkLineMax
		seen := map[string]bool{chainfuncsflow.Description(inputs[group.Primary].Candidate.Chain): true}
		for _, alternative := range group.Alternatives {
			description := chainfuncsflow.Description(inputs[alternative].Candidate.Chain)
			if description != "" && !seen[description] {
				selected.DuplicateChains = append(selected.DuplicateChains, description)
				seen[description] = true
			}
		}
		sort.Strings(selected.DuplicateChains)
		evidence.PathSelection[index] = selected
	}
	return nil
}
