// Package candidatepipeline applies shared callable candidate constraints.
package candidatepipeline

import (
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
)

// Input contains normalized call facts and candidate-specific adapters.
type Input struct {
	Candidates       []*basetypes.Node
	CallArity        basetypes.ArityRange
	HasCallArity     bool
	IsCallable       func(*basetypes.Node) bool
	PolicyDecision   func(*basetypes.Node) callablepolicy.Decision
	DeclarationArity func(*basetypes.Node) (basetypes.ArityRange, bool)
	Limit            int
}

// Outcome records one candidate and its policy reason.
type Outcome struct {
	Candidate *basetypes.Node
	Reason    string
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
		if candidate == nil || (input.IsCallable != nil && !input.IsCallable(candidate)) {
			continue
		}
		if input.PolicyDecision != nil {
			decision := input.PolicyDecision(candidate)
			switch decision.Compatibility {
			case callablepolicy.Rejected:
				result.Rejected = append(result.Rejected, Outcome{Candidate: candidate, Reason: decision.Reason})
				continue
			case callablepolicy.Indeterminate:
				result.Indeterminate = append(result.Indeterminate, Outcome{Candidate: candidate, Reason: decision.Reason})
			}
		}
		if !arityCompatible(input, candidate) {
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

// arityCompatible preserves candidates when either side lacks arity facts.
func arityCompatible(input Input, candidate *basetypes.Node) bool {
	if !input.HasCallArity || input.DeclarationArity == nil {
		return true
	}
	declaration, known := input.DeclarationArity(candidate)
	return !known || input.CallArity.Intersects(declaration)
}
