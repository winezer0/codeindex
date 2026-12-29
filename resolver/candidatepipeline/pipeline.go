// Package candidatepipeline applies shared callable candidate constraints.
package candidatepipeline

import (
	"github.com/winezer0/codeindex/resolver/argumentcompat"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
)

// Input contains normalized call facts and candidate-specific adapters.
type Input struct {
	Edge             *basetypes.Edge
	Candidates       []*basetypes.Node
	CallArity        basetypes.ArityRange
	HasCallArity     bool
	IsCallable       func(*basetypes.Node) bool
	PolicyDecision   func(*basetypes.Node) callablepolicy.Decision
	DeclarationArity func(*basetypes.Node) (basetypes.ArityRange, bool)
	ArgumentTypes    []string
	DeclarationTypes func(*basetypes.Node) []string
	Limit            int
}

// Outcome records one candidate and its policy reason.
type Outcome struct {
	Candidate       *basetypes.Node
	Reason          string
	ExclusionReason string
	Evidence        basetypes.ResolutionEvidence
}

// Evaluation contains retained candidates and complete policy outcomes.
type Evaluation struct {
	Retained      []*basetypes.Node
	Rejected      []Outcome
	Indeterminate []Outcome
	Total         int
	Limit         int
	Truncated     bool
}

// Clone returns an evaluation whose slices cannot be mutated through the source value.
func (evaluation Evaluation) Clone() Evaluation {
	evaluation.Retained = append([]*basetypes.Node(nil), evaluation.Retained...)
	evaluation.Rejected = append([]Outcome(nil), evaluation.Rejected...)
	evaluation.Indeterminate = append([]Outcome(nil), evaluation.Indeterminate...)
	return evaluation
}

// Filter applies callable kind, policy, and arity constraints in a stable order.
func Filter(input Input) Evaluation {
	result := Evaluation{Retained: make([]*basetypes.Node, 0, len(input.Candidates)), Limit: input.Limit}
	for _, candidate := range input.Candidates {
		if candidate == nil {
			continue
		}
		if conflict, found := callresolution.CandidateIdentityConflict(input.Edge, nil, candidate); found {
			result.Rejected = append(result.Rejected, Outcome{Candidate: candidate, Reason: conflict.Reason, ExclusionReason: conflict.Reason, Evidence: conflict.Evidence})
			continue
		}
		if input.IsCallable != nil && !input.IsCallable(candidate) {
			result.Rejected = append(result.Rejected, Outcome{Candidate: candidate, Reason: "callable_kind_conflict", ExclusionReason: basetypes.CandidateExclusionNameConflict})
			continue
		}
		if input.PolicyDecision != nil {
			decision := input.PolicyDecision(candidate)
			switch decision.Compatibility {
			case callablepolicy.Rejected:
				result.Rejected = append(result.Rejected, Outcome{
					Candidate: candidate, Reason: decision.Reason,
					ExclusionReason: policyExclusionReason(decision.Reason, candidate.Language), Evidence: basetypes.EvidenceLexicalScope,
				})
				continue
			case callablepolicy.Indeterminate:
				result.Indeterminate = append(result.Indeterminate, Outcome{Candidate: candidate, Reason: decision.Reason})
			}
		}
		if !arityCompatible(input, candidate) {
			result.Rejected = append(result.Rejected, Outcome{
				Candidate: candidate, Reason: basetypes.CandidateExclusionArityConflict,
				ExclusionReason: basetypes.CandidateExclusionArityConflict, Evidence: basetypes.EvidenceTypeInference,
			})
			continue
		}
		result.Retained = append(result.Retained, candidate)
	}
	return filterArgumentEvidence(input, result)
}

// filterArgumentEvidence applies conversion evidence only after identity, visibility and arity admission.
func filterArgumentEvidence(input Input, result Evaluation) Evaluation {
	input.Candidates = result.Retained
	input = supportedArgumentEvidence(input)
	result.Retained = make([]*basetypes.Node, 0, len(input.Candidates))
	for _, candidate := range input.Candidates {
		if argumentTypeConflict(input, candidate) {
			result.Rejected = append(result.Rejected, Outcome{
				Candidate: candidate, Reason: basetypes.CandidateExclusionArgumentTypeConflict,
				ExclusionReason: basetypes.CandidateExclusionArgumentTypeConflict, Evidence: basetypes.EvidenceTypeInference,
			})
			continue
		}
		result.Total++
		if input.Limit > 0 && result.Total > input.Limit {
			result.Truncated = true
			continue
		}
		result.Retained = append(result.Retained, candidate)
	}
	if result.Truncated {
		result.Retained = nil
	}
	return result
}

// supportedArgumentEvidence requires a fixed exact Java signature before using partial
// conversion knowledge to disambiguate overloads. An unknown surviving conversion
// must not become a resolved target merely because a different overload was excluded.
func supportedArgumentEvidence(input Input) Input {
	if input.DeclarationTypes == nil {
		return input
	}
	java := false
	for _, candidate := range input.Candidates {
		if candidate == nil || candidate.Language != basetypes.LanguageJava {
			continue
		}
		java = true
		if candidate.ArgCount == nil || candidate.ArgCount.Max == nil {
			continue
		}
		if argumentcompat.EvaluateLanguage(candidate.Language, input.DeclarationTypes(candidate), input.ArgumentTypes) == basetypes.EvidenceMatch {
			return input
		}
	}
	if java {
		input.ArgumentTypes = nil
	}
	return input
}

// argumentTypeConflict keeps Java vararg packing separate from fixed array parameters.
func argumentTypeConflict(input Input, candidate *basetypes.Node) bool {
	if input.DeclarationTypes == nil {
		return false
	}
	if candidate.Language == basetypes.LanguageJava && candidate.ArgCount != nil && candidate.ArgCount.Max == nil {
		return false
	}
	return argumentcompat.EvaluateLanguage(candidate.Language, input.DeclarationTypes(candidate), input.ArgumentTypes) == basetypes.EvidenceConflict
}

func policyExclusionReason(reason, language string) string {
	switch reason {
	case callablepolicy.ReasonFileVisibilityConflict:
		return basetypes.CandidateExclusionUnitIdentityConflict
	case callablepolicy.ReasonPackageVisibilityConflict:
		return basetypes.CandidateExclusionPackagePathConflict
	case callablepolicy.ReasonInternalVisibilityConflict:
		if language == basetypes.LanguageGo {
			return basetypes.CandidateExclusionAccessScopeConflict
		}
		if language == basetypes.LanguageCSharp {
			return basetypes.CandidateExclusionBuildIdentityConflict
		}
		return basetypes.CandidateExclusionVisibilityConflict
	case callablepolicy.ReasonContainerAccessConflict:
		return basetypes.CandidateExclusionAccessScopeConflict
	case callablepolicy.ReasonStaticDispatchConflict, callablepolicy.ReasonConstructorConflict:
		return basetypes.CandidateExclusionReceiverTypeConflict
	default:
		return basetypes.CandidateExclusionVisibilityConflict
	}
}

// arityCompatible preserves candidates when either side lacks arity facts.
func arityCompatible(input Input, candidate *basetypes.Node) bool {
	if !input.HasCallArity || input.DeclarationArity == nil {
		return true
	}
	declaration, known := input.DeclarationArity(candidate)
	return !known || input.CallArity.Intersects(declaration)
}
