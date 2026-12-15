package endpoint

import (
	"context"
	"errors"
	"slices"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	patternPageSize    = 500
	patternNodeLimit   = 10000
	patternMatchReason = "rule_pattern"
	invalidNextPage    = "rule endpoint: catalog continuation did not advance"
)

// resolvePattern enumerates callable nodes under a pinned native catalog identity.
func resolvePattern(ctx context.Context, source Source, selector rule.EndpointSelector, input Request) (Result, error) {
	limit := patternNodeLimit
	if input.Limit > 0 {
		limit = input.Limit
	}
	request := patternCatalogRequest(input)
	result := Result{Resolution: toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateNoMatch}}
	seen := make(map[string]struct{})
	for scanned := 0; scanned < limit; {
		if err := ctx.Err(); err != nil {
			return failedPatternResolution(result, err)
		}
		request.Limit = min(patternPageSize, limit-scanned)
		page, err := source.QueryNodes(ctx, request)
		if request.ExpectedSnapshotIdentity != "" && page.SnapshotIdentity != request.ExpectedSnapshotIdentity {
			if page.SnapshotIdentity == "" && err != nil {
				return failedPatternResolution(result, err)
			}
			return failedPatternResolution(result, errors.Join(toolscontract.ErrRevisionMismatch, err))
		}
		count := min(len(page.Nodes), request.Limit)
		scanned += count
		previous := len(result.Candidates)
		appendPatternCandidates(&result, selector, page.Nodes[:count], seen, input.Filters)
		if err != nil {
			return failedPatternResolution(result, err)
		}
		if err := hydratePatternCandidates(ctx, source, &result, previous, page.SnapshotIdentity); err != nil {
			return failedPatternResolution(result, err)
		}
		if count < len(page.Nodes) {
			return finishPatternResolution(result, true), nil
		}
		if !page.Truncated {
			return finishPatternResolution(result, false), nil
		}
		if len(page.Nodes) == 0 || page.NextOffset <= request.Offset {
			return finishPatternResolution(result, true), errors.New(invalidNextPage)
		}
		if scanned < limit && page.SnapshotIdentity == "" {
			return failedPatternResolution(result, toolscontract.ErrRevisionMismatch)
		}
		request.Offset, request.ExpectedSnapshotIdentity = page.NextOffset, page.SnapshotIdentity
	}
	return finishPatternResolution(result, true), nil
}

// failedPatternResolution retains partial evidence without calling a storage failure a budget limit.
func failedPatternResolution(result Result, err error) (Result, error) {
	result = finishPatternResolution(result, false)
	result.Incomplete = true
	result.Resolution.ResolutionState = toolscontract.SymbolResolutionStateIncomplete
	return result, err
}

// patternCatalogRequest restricts enumeration to callable nodes and caller scope.
func patternCatalogRequest(input Request) toolscontract.NodeCatalogRequest {
	scope := input.Scope
	request := toolscontract.NodeCatalogRequest{
		IdentityOnly: true,
		CatalogScope: toolscontract.CatalogScope{WorkspaceID: scope.WorkspaceID, RepoPrefix: scope.RepoPrefix, ProjectID: scope.ProjectID, ScopeID: scope.ScopeID},
		Kinds:        []basetypes.NodeKind{basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure},
	}
	if input.Filters != nil && len(input.Filters.Kinds) > 0 {
		request.Kinds = nil
		for _, kind := range input.Filters.Kinds {
			request.Kinds = append(request.Kinds, basetypes.NodeKind(kind))
		}
	}
	if scope.Language != "" {
		request.Languages = []string{scope.Language}
	} else {
		request.Languages = slices.Clone(input.PatternLanguages)
	}
	if scope.Package != "" {
		request.Packages = []string{scope.Package}
	}
	return request
}

// appendPatternCandidates retains declared-pattern identity without promoting it to an exact match.
func appendPatternCandidates(result *Result, selector rule.EndpointSelector, nodes []toolscontract.NodeInfo, seen map[string]struct{}, filters *rule.EndpointFilters) {
	for _, node := range nodes {
		if node.ID == "" || !patternKindAllowed(node.Kind, filters) || !filters.Allows(string(node.Kind), node.Package) || !selector.Matches(node.Name, node.QualName) {
			continue
		}
		if _, exists := seen[node.ID]; exists {
			continue
		}
		seen[node.ID] = struct{}{}
		result.Candidates = append(result.Candidates, toolscontract.SymbolCandidate{
			Node: node, MatchReason: patternMatchReason, IdentityConstrained: true,
		})
	}
}

// patternKindAllowed applies explicit kind selection or the default callable catalog boundary.
func patternKindAllowed(kind basetypes.NodeKind, filters *rule.EndpointFilters) bool {
	if filters != nil && len(filters.Kinds) > 0 {
		return slices.Contains(filters.Kinds, string(kind))
	}
	return basetypes.IsCallableNodeKind(kind)
}

// finishPatternResolution distinguishes bounded selection from complete absence.
func finishPatternResolution(result Result, incomplete bool) Result {
	result.Incomplete = incomplete
	result.Resolution.Candidates = result.Candidates
	result.Resolution.CandidateCount = len(result.Candidates)
	result.Resolution.Truncated = incomplete
	if incomplete {
		result.Resolution.ResolutionState = toolscontract.SymbolResolutionStateIncomplete
	} else if len(result.Candidates) > 0 {
		result.Resolution.ResolutionState = toolscontract.SymbolResolutionStateConstrainedCandidates
	}
	return result
}
