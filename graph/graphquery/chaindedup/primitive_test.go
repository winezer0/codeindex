package chaindedup

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// Selection describes a primitive selector result for the existing unit assertions.
type Selection struct {
	Index           int
	DuplicateChains []string
}

// retainIndexes exercises the internal primitive, independently of pipeline composition.
func retainIndexes(candidates []Candidate, policy selectionPolicy) ([]int, error) {
	return retain(candidates, policy, nil)
}

// deduplicateForTest exercises the sole public pipeline for each primitive policy.
func deduplicateForTest(candidates []Candidate, policy selectionPolicy) ([]Selection, error) {
	if !policy.Valid() {
		return nil, ErrUnsupportedPolicy
	}
	step := map[selectionPolicy]Step{policyExact: StepExact, policySemantic: StepSemantic, policyCovered: StepCovered, policyFunctionFlow: StepFunctionFlow}[policy]
	inputs := make([]QueryCandidate, len(candidates))
	for i, c := range candidates {
		inputs[i] = QueryCandidate{Candidate: c}
	}
	groups, err := DeduplicateChains(inputs, Options{Steps: []Step{step}})
	if err != nil {
		return nil, err
	}
	var result []Selection
	for _, g := range groups {
		selected := Selection{Index: g.Primary}
		for _, i := range g.Alternatives {
			appendDescriptionForTest(&selected, candidates[g.Primary], candidates[i])
		}
		sort.Strings(selected.DuplicateChains)
		result = append(result, selected)
	}
	return result, nil
}

// appendDescription deduplicates display strings and omits a repetition of the main chain.
func appendDescriptionForTest(selection *Selection, main, duplicate Candidate) {
	description := chainfuncsflow.Description(duplicate.Chain)
	if description == "" || description == chainfuncsflow.Description(main.Chain) {
		return
	}
	for _, existing := range selection.DuplicateChains {
		if existing == description {
			return
		}
	}
	selection.DuplicateChains = append(selection.DuplicateChains, description)
}
