package traverse

import (
	"context"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
)

const (
	queryCancelledMessage            = "query context was cancelled"
	queryDepthBudgetMessage          = "query depth budget was exhausted"
	queryNodeOccurrenceBudgetMessage = "query per-path node occurrence budget was exhausted"
	queryEdgeBudgetMessage           = "query edge budget was exhausted"
	queryStateBudgetMessage          = "query state budget was exhausted"
	queryPathBudgetMessage           = "query path budget was exhausted"
	queryFanoutBudgetMessage         = "query fan-out budget was exhausted"
	queryBoundedMessage              = "query traversal was bounded"
)

// recordQueryBound records each encountered bound once, without inferring it from totals.
func recordQueryBound(result *QueryResult, code string, lowerBound int) {
	result.Truncated = true
	if containsString(result.Stats.TruncationReasons, code) {
		return
	}
	result.Stats.TruncationReasons = append(result.Stats.TruncationReasons, code)
	result.Diagnostics = append(result.Diagnostics, QueryDiagnostic{Code: code, Message: queryBoundMessage(code), Count: 1})
	result.Gaps = appendQueryGap(result.Gaps, QueryGap{
		Code: code, Scope: analysiscontract.GapScopeQuery, Truncated: true, LowerBound: lowerBound,
	})
}

// queryBoundMessage describes the dimension that actually stopped expansion.
func queryBoundMessage(code string) string {
	switch code {
	case graphquery.TruncationCancelled:
		return queryCancelledMessage
	case graphquery.TruncationMaxCandidates:
		return candidateBudgetMessage
	case graphquery.TruncationMaxDepth:
		return queryDepthBudgetMessage
	case graphquery.TruncationMaxNodeOccurrences:
		return queryNodeOccurrenceBudgetMessage
	case graphquery.TruncationMaxEdges:
		return queryEdgeBudgetMessage
	case graphquery.TruncationStateBudget:
		return queryStateBudgetMessage
	case graphquery.TruncationPathBudget:
		return queryPathBudgetMessage
	case graphquery.TruncationFanoutBudget:
		return queryFanoutBudgetMessage
	default:
		return queryBoundedMessage
	}
}

// appendEnumeratedPath applies the path limit to normal and boundary finalization alike.
func appendEnumeratedPath(ctx context.Context, result *QueryResult, path Path, policy Policy, pairSelection bool) {
	if pairSelection && policy.ReturnMode != querypolicy.ReturnTopPaths && replaceEnumeratedPair(ctx, result, path, policy.ReturnMode) {
		return
	}
	if len(result.Paths) >= policy.Budget.MaxPaths {
		recordQueryBound(result, graphquery.TruncationPathBudget, policy.Budget.MaxPaths+1)
		return
	}
	result.Paths = append(result.Paths, path)
	result.Reachable = append(result.Reachable, path.Nodes[len(path.Nodes)-1])
}

// replaceEnumeratedPair keeps ranking alternatives without retaining unbounded path copies.
func replaceEnumeratedPair(ctx context.Context, result *QueryResult, path Path, mode ReturnMode) bool {
	for index, existing := range result.Paths {
		if endpointPairKey(existing) != endpointPairKey(path) {
			continue
		}
		ranked, err := identityCache(ctx).rankPaths([]Path{existing, path})
		if err != nil {
			result.Error = err
			return true
		}
		if betterRankedPath(ranked[1], ranked[0], mode) {
			result.Paths[index] = path
		}
		return true
	}
	return false
}
