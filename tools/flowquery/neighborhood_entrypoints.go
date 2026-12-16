package flowquery

import (
	"context"
	"fmt"
	"sort"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/entrypoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const invalidEntrypointNeighborhood = "%w: entry-aware neighborhoods require reverse call flow"

// neighborhoodEntrypoints classifies only nodes admitted to the current reverse frontier.
func (s *Service) neighborhoodEntrypoints(req NeighborhoodRequest, policy *querypolicy.Policy) (*entrypointBoundaryProbe, error) {
	if !req.PreferEntrypoints {
		return nil, nil
	}
	if req.Direction != querypolicy.DirectionReverse || req.Flow.Profile != basetypes.FlowCall {
		return nil, fmt.Errorf(invalidEntrypointNeighborhood, toolscontract.ErrInvalidFlowQuery)
	}
	probe := &entrypointBoundaryProbe{resolver: entrypoint.NewResolver(s.store), seen: make(map[string]bool), known: make(map[string]bool), kinds: make(map[string]map[string]bool),
		request: toolscontract.FindEntrypointsRequest{
			WorkspaceID: req.Flow.WorkspaceID, RepoPrefix: req.Flow.RepoPrefix, ProjectID: req.Flow.ProjectID,
			ScopeID: req.Flow.ScopeID, IncludeModules: true, IncludeTests: true,
		}, receipt: toolscontract.EntrypointDiscoveryReceipt{CoverageUnknown: true, KindCounts: make(map[string]int)}}
	policy.BoundaryClassifier = probe.classify
	policy.PreferBoundaryPaths = true
	return probe, nil
}

// entrypointBoundaryProbe owns classification reuse within one query and immutable graph snapshot.
type entrypointBoundaryProbe struct {
	resolver *entrypoint.Resolver
	request  toolscontract.FindEntrypointsRequest
	receipt  toolscontract.EntrypointDiscoveryReceipt
	seen     map[string]bool
	known    map[string]bool
	kinds    map[string]map[string]bool
}

// classify reuses entry rules without rescanning previously inspected frontier nodes.
func (probe *entrypointBoundaryProbe) classify(ctx context.Context, ids []string) (map[string]bool, error) {
	var pending []string
	for _, id := range ids {
		if !probe.seen[id] && !basetypes.IsUnresolvedTarget(id) {
			pending = append(pending, id)
		}
	}
	findings, err := probe.resolver.ResolveNodes(ctx, probe.request, pending)
	if err != nil {
		return nil, err
	}
	for _, id := range pending {
		probe.seen[id] = true
	}
	for _, finding := range findings {
		probe.observe(finding)
	}
	probe.receipt.ScannedNodes = len(probe.seen)
	probe.receipt.KnownCount = len(probe.known)
	return probe.known, nil
}

// observe retains independent entry kinds without counting repeated observations twice.
func (probe *entrypointBoundaryProbe) observe(finding toolscontract.EntrypointFinding) {
	id := finding.Node.ID
	probe.known[id] = true
	if probe.kinds[id] == nil {
		probe.kinds[id] = make(map[string]bool)
	}
	for _, kind := range finding.Kinds {
		if !probe.kinds[id][kind] {
			probe.kinds[id][kind] = true
			probe.receipt.KindCounts[kind]++
		}
	}
}

// boundaries freezes the explicit and discovered stops for effective-policy reporting.
func (probe *entrypointBoundaryProbe) boundaries(explicit []string) []string {
	ids := make(map[string]bool, len(explicit)+len(probe.known))
	for _, id := range explicit {
		ids[id] = true
	}
	for id := range probe.known {
		ids[id] = true
	}
	result := make([]string, 0, len(ids))
	for id := range ids {
		result = append(result, id)
	}
	sort.Strings(result)
	return result
}
