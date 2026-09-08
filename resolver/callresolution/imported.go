package callresolution

import "github.com/winezer0/parser/basetypes"

// ImportedMatch identifies the evidence tier selected for an imported symbol.
type ImportedMatch string

const (
	// ImportedMatchNone means no imported candidate tier was selected.
	ImportedMatchNone ImportedMatch = ""
	// ImportedMatchPath means one exact physical import path matched.
	ImportedMatchPath ImportedMatch = "path"
	// ImportedMatchReachable means a candidate was found in a reachable directory.
	ImportedMatchReachable ImportedMatch = "reachable"
	// ImportedMatchRepository means a same-repository candidate was selected.
	ImportedMatchRepository ImportedMatch = "repository"
	// ImportedMatchWorkspace means a different-repository workspace candidate was selected.
	ImportedMatchWorkspace ImportedMatch = "workspace"
	// ImportedMatchWorkspaceFallback means workspace lookup fell back to any repository.
	ImportedMatchWorkspaceFallback ImportedMatch = "workspace_fallback"
	// ImportedMatchFallback means only the complete candidate set remains.
	ImportedMatchFallback ImportedMatch = "fallback"
)

// ImportedCandidateFact describes import-scope evidence for one candidate.
type ImportedCandidateFact struct {
	Node           *basetypes.Node
	PathMatch      bool
	Reachable      bool
	SameRepository bool
	SameWorkspace  bool
	CallerRepo     bool
}

// ImportedCandidateRequest contains tiered imported-call evidence.
type ImportedCandidateRequest struct {
	Facts           []ImportedCandidateFact
	WorkspaceScoped bool
}

// ImportedCandidateResult describes the selected tier and candidates.
type ImportedCandidateResult struct {
	Match      ImportedMatch
	Candidate  *basetypes.Node
	Candidates []*basetypes.Node
}

// ResolveImportedCandidate applies path, reachability, repository, workspace, and fallback precedence.
func ResolveImportedCandidate(request ImportedCandidateRequest) ImportedCandidateResult {
	pathMatches := matchingImported(request.Facts, func(fact ImportedCandidateFact) bool { return fact.PathMatch })
	if len(pathMatches) == 1 {
		return ImportedCandidateResult{Match: ImportedMatchPath, Candidate: pathMatches[0]}
	}
	if candidate := firstImported(request.Facts, func(fact ImportedCandidateFact) bool { return fact.Reachable }); candidate != nil {
		return ImportedCandidateResult{Match: ImportedMatchReachable, Candidate: candidate}
	}
	if candidate := firstImported(request.Facts, func(fact ImportedCandidateFact) bool { return fact.SameRepository }); candidate != nil {
		return ImportedCandidateResult{Match: ImportedMatchRepository, Candidate: candidate}
	}
	if request.WorkspaceScoped {
		if candidate := firstImported(request.Facts, func(fact ImportedCandidateFact) bool { return fact.SameWorkspace && !fact.CallerRepo }); candidate != nil {
			return ImportedCandidateResult{Match: ImportedMatchWorkspace, Candidate: candidate}
		}
		candidate := firstImported(request.Facts, func(fact ImportedCandidateFact) bool { return fact.SameWorkspace })
		return ImportedCandidateResult{Match: ImportedMatchWorkspaceFallback, Candidate: candidate}
	}
	return ImportedCandidateResult{Match: ImportedMatchFallback, Candidates: matchingImported(request.Facts, func(ImportedCandidateFact) bool { return true })}
}

// matchingImported returns all non-nil candidates satisfying one tier predicate.
func matchingImported(facts []ImportedCandidateFact, matches func(ImportedCandidateFact) bool) []*basetypes.Node {
	result := make([]*basetypes.Node, 0, len(facts))
	for _, fact := range facts {
		if fact.Node != nil && matches(fact) {
			result = append(result, fact.Node)
		}
	}
	return result
}

// firstImported returns the first non-nil candidate satisfying one tier predicate.
func firstImported(facts []ImportedCandidateFact, matches func(ImportedCandidateFact) bool) *basetypes.Node {
	for _, fact := range facts {
		if fact.Node != nil && matches(fact) {
			return fact.Node
		}
	}
	return nil
}
