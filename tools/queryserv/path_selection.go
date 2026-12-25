package queryserv

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// selectFlowPaths attaches a view without changing original outcomes, evidence or budgets.
func (s *Service) selectFlowPaths(ctx context.Context, evidence *toolscontract.FlowEvidence, options chaindedup.Options) error {
	steps, err := options.ResolveSteps()
	if err != nil {
		return err
	}
	if options.Scheme == "" && options.Steps == nil {
		return nil
	}
	needsFunctions := slices.Contains(steps, chaindedup.StepFunctionFlow) || slices.Contains(steps, chaindedup.StepNearbyLine)
	covered := slices.Contains(steps, chaindedup.StepCovered)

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
		relations := toolscontract.PathCoverageRelations(path)
		if needsFunctions || covered && path.HasAsyncInvocation() {
			facts, err := s.QueryChainFacts(ctx, toolscontract.ChainFactsRequest{Path: path, ExpectedSnapshotIdentity: evidence.SnapshotIdentity, IncludeCoverage: covered})
			if err != nil {
				return err
			}
			chain = facts.Chain
			if len(facts.CoverageRelations) == len(path.Edges) {
				relations = facts.CoverageRelations
			}
		}
		for index := range chain.Nodes {
			chain.Nodes[index].Name = nodes[chain.Nodes[index].ID].Name
		}
		// A snapshot namespaces graph identities; path labels are retained metadata, not flow identity.
		group := fmt.Sprintf("%q", evidence.SnapshotIdentity)
		candidate := chaindedup.Candidate{Nodes: path.NodeIDs, GroupKey: group, Chain: chain, Confidence: path.Confidence, State: path.State, PathLength: len(path.Edges), StableKey: path.ID}
		candidate.Relations = relations
		for edgeIndex := range chain.Edges {
			candidate.Edges = append(candidate.Edges, string(path.Edges[edgeIndex].Kind))
		}
		var root toolscontract.NodeInfo
		if len(path.NodeIDs) > 0 {
			root = nodes[path.NodeIDs[0]]
		}
		inputs[index] = chaindedup.QueryCandidate{Candidate: candidate, Entry: toolscontract.EntryFromPath(path, root, group, path.ID), Incomplete: path.Truncated}
	}
	groups, err := chaindedup.DeduplicateChains(inputs, options)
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
