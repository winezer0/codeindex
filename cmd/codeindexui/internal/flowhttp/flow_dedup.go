package flowhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	removedFlowRetentionMessage = "path_retention was removed; use result_dedup or result_dedup_steps"
	flowPathCandidateMultiplier = 4
	flowPathCandidateLimit      = 500
)

// normalizeFlowDedup resolves the default display plan without rewriting explicit order or empty lists.
func normalizeFlowDedup(options chaindedup.Options) (chaindedup.Options, error) {
	if options.Scheme == "" && options.Steps == nil {
		options.Scheme = chaindedup.QueryBalanced
	}
	_, err := options.ResolveSteps()
	return options, err
}

// flowDedupFromURL preserves absent versus explicitly empty step lists in GET requests.
func flowDedupFromURL(r *http.Request) (chaindedup.Options, error) {
	if r.URL.Query().Has("path_retention") {
		return chaindedup.Options{}, errors.New(removedFlowRetentionMessage)
	}
	options := chaindedup.Options{Scheme: chaindedup.QueryScheme(r.URL.Query().Get("result_dedup"))}
	if values, ok := r.URL.Query()["result_dedup_steps"]; ok {
		if err := json.Unmarshal([]byte(strings.Join(values, "")), &options.Steps); err != nil {
			return options, err
		}
	}
	return normalizeFlowDedup(options)
}

// deduplicateFlowPaths applies the selected ordered plan to immutable native path facts.
func deduplicateFlowPaths(ctx context.Context, paths []flowPath, options chaindedup.Options, facts toolscontract.ChainFactsService) ([]flowPath, error) {
	steps, err := options.ResolveSteps()
	if err != nil {
		return paths, err
	}
	needsFunctions := slices.Contains(steps, chaindedup.StepFunctionFlow) || slices.Contains(steps, chaindedup.StepNearbyLine)
	covered := slices.Contains(steps, chaindedup.StepCovered)
	candidates := make([]chaindedup.QueryCandidate, len(paths))
	for index, path := range paths {
		candidates[index].Candidate = chaindedup.Candidate{
			Nodes:      flowPathNodeIDs(path),
			Edges:      flowPathEdgeKinds(path),
			Confidence: path.Confidence,
			State:      string(path.State),
			Priority:   flowPathClassificationRank(path.Classification),
			PathLength: len(path.Edges),
			StableKey:  flowPathStableKey(path),
			GroupKey:   fmt.Sprintf("%q:%q:%q:%q", path.snapshotIdentity, path.Direction, path.RootID, path.Classification),
			Relations:  flowCoverageRelations(path),
		}
		var chain chainfuncsflow.Chain
		if len(path.nativePath.NodeIDs) > 0 {
			var err error
			chain, err = toolscontract.ChainFromPath(path.nativePath)
			if err != nil {
				return paths, err
			}
		}
		if (needsFunctions || covered && path.nativePath.HasAsyncInvocation()) && facts != nil && len(path.nativePath.Edges) > 0 && !path.nativePath.Truncated {
			resolved, err := facts.QueryChainFacts(ctx, toolscontract.ChainFactsRequest{Path: path.nativePath, ExpectedSnapshotIdentity: path.snapshotIdentity, IncludeCoverage: covered})
			if err != nil {
				return paths, err
			}
			chain = resolved.Chain
			if len(resolved.CoverageRelations) == len(path.nativePath.Edges) {
				candidates[index].Candidate.Relations = resolved.CoverageRelations
			}
		}
		candidates[index].Candidate.Chain = chain
		candidates[index].Incomplete = path.nativePath.Truncated
		candidates[index].Entry = flowEntryCandidate(path)
		candidates[index].Entry.GroupKey = candidates[index].Candidate.GroupKey

	}
	groups, err := chaindedup.DeduplicateChains(candidates, options)
	if err != nil {
		return paths, err
	}
	retained := make([]flowPath, 0, len(groups))
	for _, group := range groups {
		path := paths[group.Primary]
		path.EntryEvidence = slices.Clone(path.EntryEvidence)
		seen := map[string]bool{}
		if len(path.Nodes) > 0 && path.Nodes[0] != nil {
			seen[path.Nodes[0].ID] = true
		}
		for _, e := range path.EntryEvidence {
			seen[e.NodeID] = true
		}
		for _, alt := range group.Alternatives {
			if evidence, ok := flowPathEntryEvidence(paths[alt]); ok && !seen[evidence.NodeID] && alternativeEntryEvidence(path, evidence) {
				seen[evidence.NodeID] = true
				path.EntryEvidence = append(path.EntryEvidence, evidence)
			}
		}
		retained = append(retained, path)
	}
	return retained, nil
}

// alternativeEntryEvidence excludes interior call suffixes from the route entry list.
func alternativeEntryEvidence(primary flowPath, evidence flowEntryEvidence) bool {
	if !basetypes.IsCallableNodeKind(basetypes.NodeKind(evidence.Kind)) || len(primary.Nodes) < 2 ||
		!flowContractEntryCanonical(primary.Nodes[0], primary) {
		return true
	}
	return primary.Nodes[1] != nil && primary.Nodes[1].ID == evidence.NodeID
}

// selectFlowPaths borrows function facts only for plans requiring ownership projection.
func (s *handler) selectFlowPaths(ctx context.Context, paths []flowPath, options chaindedup.Options) ([]flowPath, error) {
	steps, err := options.ResolveSteps()
	if err != nil {
		return paths, err
	}
	if !slices.Contains(steps, chaindedup.StepFunctionFlow) && !slices.Contains(steps, chaindedup.StepNearbyLine) {
		return deduplicateFlowPaths(ctx, paths, options, nil)
	}
	var selected []flowPath
	err = withNativeFlow(ctx, s.state, func(resources nativeFlowResources) error {
		return resources.read(ctx, func(reader nativeFlowReader) error {
			facts, ok := reader.(toolscontract.ChainFactsService)
			if !ok {
				return errors.New("flow query service does not provide chain facts")
			}
			var err error
			selected, err = deduplicateFlowPaths(ctx, paths, options, facts)
			return err
		})
	})
	if err != nil {
		return paths, err
	}
	return selected, nil
}

// flowCoverageRelations maps HTTP relation fields to the shared semantic contract.
func flowCoverageRelations(path flowPath) []chaindedup.Relation {
	result := make([]chaindedup.Relation, len(path.Edges))
	for index, edge := range path.Edges {
		if edge == nil {
			continue
		}
		native := toolscontract.EdgeInfo{Kind: basetypes.EdgeKind(edge.Kind),
			SourceFile: edge.FilePath, Line: edge.Line, SourceCol: edge.SourceCol,
			CallSiteID: edge.CallSiteID, OccurrenceID: edge.OccurrenceID, CallerCallable: edge.CallerCallable,
			TraversalDirection: edge.TraversalDirection, CallBoundaryKind: edge.CallBoundaryKind,
			CallReceiverMode: edge.CallReceiverMode, DynamicMechanism: edge.DynamicMechanism,
			DynamicExpression: edge.DynamicExpression, DynamicKey: edge.DynamicKey,
			DynamicKeyKind: edge.DynamicKeyKind, DynamicReceiver: edge.DynamicReceiver,
			ArgIndex: edge.ArgIndex, HasArgIndex: edge.HasArgIndex,
			ReturnPosition: edge.ReturnPosition, HasReturnPosition: edge.HasReturnPosition,
			TargetRelation: edge.TargetRelation,
		}
		if binding, ok := graphview.FrameworkBindingOf(edge); ok {
			native.SetFrameworkBinding(binding)
		}
		result[index] = chaindedup.Relation{Identity: native.OccurrenceCoverageIdentity(), Origin: edge.Origin, State: string(edge.State)}
	}
	return result
}

// flowPathCandidateBudget leaves room for semantic deduplication before display truncation.
func flowPathCandidateBudget(displayLimit int) int {
	return chaindedup.CandidateBudget(displayLimit, flowPathCandidateMultiplier, flowPathCandidateLimit)
}

// limitFlowPaths applies the requested display limit after path retention.
func limitFlowPaths(paths []flowPath, limit int) ([]flowPath, bool) {
	if len(paths) <= limit {
		return paths, false
	}
	return paths[:limit], true
}

// flowPathNodeIDs returns the ordered semantic node identity.
func flowPathNodeIDs(path flowPath) []string {
	result := make([]string, 0, len(path.Nodes))
	for _, node := range path.Nodes {
		if node != nil {
			result = append(result, node.ID)
		}
	}
	return result
}

// flowPathEdgeKinds returns the ordered edge semantics used by coverage and stable ordering.
func flowPathEdgeKinds(path flowPath) []string {
	result := make([]string, 0, len(path.Edges))
	for _, edge := range path.Edges {
		if edge != nil {
			result = append(result, edge.Kind)
		}
	}
	return result
}

// flowPathClassificationRank prefers stronger evidence for duplicate paths.
func flowPathClassificationRank(classification string) int {
	switch classification {
	case basetypes.ValueProofVerified:
		return 0
	case basetypes.ValueProofCandidate:
		return 1
	case toolscontract.FlowPathExecutionOnly:
		return 2
	default:
		return 3
	}
}
