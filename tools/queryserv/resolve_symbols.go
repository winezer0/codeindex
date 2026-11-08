package queryserv

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/seed"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// ResolveSymbolCandidates uses CodeIndex seed identity rules for graph endpoints.
func (s *Service) ResolveSymbolCandidates(ctx context.Context, req toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return toolscontract.ResolveSymbolCandidatesResult{}, toolscontract.ErrEmptyQuery
	}
	limit := req.Limit
	if limit <= 0 {
		limit = toolscontract.DefaultSymbolCandidateLimit
	}
	resolved, err := seed.NewSeedResolver(s.store).ResolveDetailed(ctx, graphquery.SeedQuery{
		Text: query, Language: req.Scope.Language, RequireLanguage: req.Scope.Language != "", WorkspaceID: req.Scope.WorkspaceID,
		RepoPrefix: req.Scope.RepoPrefix, ProjectID: req.Scope.ProjectID,
		ScopeID: req.Scope.ScopeID, Package: req.Scope.Package,
	}, graphquery.SeedResolvePolicy{
		AllowFuzzy: true, RequireQualifiedIdentity: true, AllowTextIdentityLookup: true, MaxCandidates: limit,
	})
	if err != nil {
		return toolscontract.ResolveSymbolCandidatesResult{}, err
	}
	result := toolscontract.ResolveSymbolCandidatesResult{
		CandidateCount: resolved.CandidateCount,
		Truncated:      resolved.Truncated,
	}
	for _, candidate := range resolved.Candidates {
		result.Candidates = append(result.Candidates, toolscontract.SymbolCandidate{
			Node: nodeInfo(candidate.Node), MatchReason: candidate.Reason,
			Evidence: append([]string(nil), candidate.Evidence...), ExactMatch: candidate.Exact,
			QualifiedIdentity: candidate.ExactIdentity, IdentityConstrained: candidate.IdentityConstrained,
		})
	}
	result.ResolutionState = symbolCandidateResolutionState(resolved)
	return result, nil
}

func symbolCandidateResolutionState(resolution graphquery.SeedResolution) toolscontract.SymbolResolutionState {
	if resolution.Truncated {
		return toolscontract.SymbolResolutionStateIncomplete
	}
	if resolution.CandidateCount == 0 {
		return toolscontract.SymbolResolutionStateNoMatch
	}
	allExact := true
	allExactIdentity := true
	allIdentityConstrained := true
	for _, candidate := range resolution.Candidates {
		allExact = allExact && candidate.Exact
		allExactIdentity = allExactIdentity && candidate.ExactIdentity
		allIdentityConstrained = allIdentityConstrained && candidate.IdentityConstrained
	}
	if allExactIdentity && len(resolution.Candidates) == 1 {
		return toolscontract.SymbolResolutionStateExact
	}
	if allExactIdentity || (allExact && len(resolution.Candidates) > 1 && !allIdentityConstrained) {
		return toolscontract.SymbolResolutionStateAmbiguous
	}
	return toolscontract.SymbolResolutionStateConstrainedCandidates
}
