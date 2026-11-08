package codegraph

import (
	"context"
	"slices"

	"github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// prepareOccurrence retains the bounded resolution before attempting any value-slot queries.
func prepareOccurrence(ctx context.Context, source Source, request Request, index int, prepared *Prepared) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	match := request.Matches[index]
	resolution, err := codeanchor.Resolve(ctx, source, codeanchor.ResolveRequest{
		Range:      codeanchor.SourceRange{FilePath: match.Text.FilePath, StartLine: match.Text.StartLine, StartCol: match.Text.StartColumn, EndLine: match.Text.EndLine, EndCol: match.Text.EndColumn},
		SourceRoot: request.SourceRoot, WorkspaceID: request.Scope.WorkspaceID, RepoPrefix: request.Scope.RepoPrefix, ProjectID: request.Scope.ProjectID, ScopeID: request.Scope.ScopeID,
	})
	prepared.Occurrences[index] = Occurrence{Resolution: resolution, Processed: true}
	if resolution.Catalog.SnapshotIdentity != "" && resolution.Catalog.SnapshotIdentity != prepared.SnapshotIdentity {
		return toolscontract.ErrRevisionMismatch
	}
	if err != nil {
		return err
	}
	prepared.Incomplete = prepared.Incomplete || resolution.Catalog.Truncated || slices.Contains(resolution.GapCodes, codeanchor.GapCandidateTruncated)
	for _, candidate := range resolution.Candidates {
		binding := codeanchor.Bind(candidate, match.Role)
		bindingIndex := len(prepared.Occurrences[index].Bindings)
		prepared.Occurrences[index].Bindings = append(prepared.Occurrences[index].Bindings, binding)
		node := effectiveNode(candidate, binding, request.Rule.GetMode())
		if node == nil || node.ID == "" {
			continue
		}
		if !endpointAllowed(node, request.Rule, match.Role) {
			prepared.Occurrences[index].ExcludedBindings = append(prepared.Occurrences[index].ExcludedBindings, bindingIndex)
			continue
		}
		endpoints, err := normalize(ctx, source, node, request.Rule, match.Role)
		if err != nil {
			return err
		}
		for _, endpoint := range endpoints {
			bound := Endpoint{Endpoint: pathmatch.Endpoint{Endpoint: endpoint.Clone()}, MatchIndex: index, BindingIndex: bindingIndex}
			if match.Role == rule.EndpointSource {
				prepared.Sources = append(prepared.Sources, bound)
			} else {
				prepared.Sinks = append(prepared.Sinks, bound)
			}
		}
	}
	return nil
}

// effectiveNode separates carrier identity from enclosing execution ownership.
func effectiveNode(candidate codeanchor.Candidate, binding codeanchor.Binding, mode rule.RuleMode) *toolscontract.NodeInfo {
	if mode == rule.ModeTF && binding.CarrierNodeID != "" && candidate.MatchedNode != nil {
		return candidate.MatchedNode
	}
	if binding.TraversalNodeID == "" {
		return nil
	}
	if candidate.CallableNode != nil {
		return candidate.CallableNode
	}
	return candidate.MatchedNode
}

// endpointAllowed applies the existing role-specific node policy.
func endpointAllowed(node *toolscontract.NodeInfo, current *rule.Rule, role rule.EndpointRole) bool {
	filters := current.SinkFilters
	if role == rule.EndpointSource {
		filters = current.SourceFilters
	}
	return filters.Allows(string(node.Kind), node.Package)
}

// normalize reuses native slot discovery while preserving unbound CODE evidence.
func normalize(ctx context.Context, source Source, node *toolscontract.NodeInfo, current *rule.Rule, role rule.EndpointRole) ([]valueendpoint.Endpoint, error) {
	options := valueendpoint.EndpointResolveOptions{AllowDirect: true, AllowDiscovery: current.GetMode() == rule.ModeTF, KeepUnbound: true, Discovery: valueendpoint.DiscoveryOptions{Depth: current.MaxDepth, MaxPaths: discoveryPaths}}
	matcher := func(candidate *toolscontract.NodeInfo) bool { return candidate != nil }
	if role == rule.EndpointSource {
		endpoints, _, err := valueendpoint.ResolveSourceEndpoints(ctx, source, []*toolscontract.NodeInfo{node}, matcher, options)
		return endpoints, err
	}
	endpoints, _, err := valueendpoint.ResolveSinkEndpoints(ctx, source, []*toolscontract.NodeInfo{node}, matcher, options)
	return endpoints, err
}
