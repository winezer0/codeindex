package quality

import "github.com/winezer0/parser/basetypes"

// CallTargetExpectation pairs one call edge with its known expected target.
type CallTargetExpectation struct {
	Edge             *basetypes.Edge
	ExpectedTargetID string
}

// CandidateRecallReport measures candidate usefulness without treating candidates as resolved facts.
type CandidateRecallReport struct {
	LabeledCalls       int `json:"labeled_calls"`
	ResolvedCorrect    int `json:"resolved_correct"`
	IncorrectResolved  int `json:"incorrect_resolved"`
	NoCandidate        int `json:"no_candidate"`
	Top1Hits           int `json:"top1_hits"`
	Top3Hits           int `json:"top3_hits"`
	Top5Hits           int `json:"top5_hits"`
	CandidateBranches  int `json:"candidate_branches"`
	MaxCandidateBranch int `json:"max_candidate_branch"`
}

// CandidateRecall evaluates expected targets against resolved edges and ordered candidate sets.
func CandidateRecall(expectations []CallTargetExpectation) CandidateRecallReport {
	report := CandidateRecallReport{}
	for _, expectation := range expectations {
		if expectation.Edge == nil || expectation.ExpectedTargetID == "" {
			continue
		}
		report.LabeledCalls++
		if basetypes.IsResolvedTarget(expectation.Edge.To) {
			if expectation.Edge.To == expectation.ExpectedTargetID {
				report.ResolvedCorrect++
			} else {
				report.IncorrectResolved++
			}
			continue
		}
		ids := orderedCandidateIDs(expectation.Edge)
		if len(ids) == 0 {
			report.NoCandidate++
			continue
		}
		report.CandidateBranches += len(ids)
		if len(ids) > report.MaxCandidateBranch {
			report.MaxCandidateBranch = len(ids)
		}
		position := candidatePosition(ids, expectation.ExpectedTargetID)
		if position == 0 {
			report.Top1Hits++
		}
		if position >= 0 && position < 3 {
			report.Top3Hits++
		}
		if position >= 0 && position < 5 {
			report.Top5Hits++
		}
	}
	return report
}

func orderedCandidateIDs(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	switch values := edge.Meta[basetypes.MetaCandidateIDs].(type) {
	case []string:
		return append([]string(nil), values...)
	case []any:
		result := make([]string, 0, len(values))
		for _, value := range values {
			if id, ok := value.(string); ok && id != "" {
				result = append(result, id)
			}
		}
		return result
	default:
		return nil
	}
}

func candidatePosition(ids []string, expected string) int {
	for index, id := range ids {
		if id == expected {
			return index
		}
	}
	return -1
}
