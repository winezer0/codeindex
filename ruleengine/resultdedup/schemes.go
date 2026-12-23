package resultdedup

import (
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// Scheme selects an explicit reconciliation contract. Empty retains historical behavior.
type Scheme string

const (
	SchemeExact        Scheme = "exact"
	SchemeEntries      Scheme = "entries"
	SchemeCovered      Scheme = "covered"
	SchemeFunctionFlow Scheme = "function_flow"
	SchemeNearbyLine   Scheme = "nearby_line"
)

// Valid accepts explicit schemes and the unchanged default.
func (scheme Scheme) Valid() bool {
	return scheme == "" || scheme == SchemeExact || scheme == SchemeEntries || scheme == SchemeCovered || scheme == SchemeFunctionFlow || scheme == SchemeNearbyLine
}

// Options selects the historical default, one preset, or explicit primitive steps.
// Non-nil empty Steps deliberately retains every record.
type Options struct {
	Scheme Scheme
	Steps  []chaindedup.Step
}

// DeduplicateRuleResults reconciles compatible records in the requested step order.
// It delegates every chain decision to chaindedup and aggregates discovery metadata only.
func DeduplicateRuleResults(candidates []Candidate, options Options) ([]Selection, error) {
	plan, err := options.chainPlan()
	if err != nil {
		return nil, err
	}
	inputs := make([]chaindedup.QueryCandidate, len(candidates))
	for index, candidate := range candidates {
		chain := candidate.Chain
		chain.GroupKey = boundary(candidate, index)
		inputs[index] = chaindedup.QueryCandidate{Candidate: chain, Entry: candidate.Entry,
			Incomplete: candidate.Incomplete, SinkLineMin: candidate.SinkLineMin, SinkLineMax: candidate.SinkLineMax}
		if options.Scheme == "" && options.Steps == nil {
			inputs[index].ExactContext = candidate.ExactContext
		}
	}
	groups, err := chaindedup.DeduplicateChains(inputs, plan)
	if err != nil {
		return nil, err
	}
	result := make([]Selection, len(groups))
	flowIdentity := len(plan.Steps) > 0 && plan.Steps[len(plan.Steps)-1] == chaindedup.StepFunctionFlow
	for index, group := range groups {
		main := candidates[group.Primary]
		selection := Selection{Index: group.Primary, Identity: chainfuncsflow.ExactKey(main.Chain.Chain),
			SinkLineMin: group.SinkLineMin, SinkLineMax: group.SinkLineMax}
		if flowIdentity {
			if flow, valid := chainfuncsflow.Project(main.Chain.Chain); valid {
				selection.Identity = flow.Key(false)
			}
		}
		all := append([]int{group.Primary}, group.Alternatives...)
		for _, original := range all {
			selection.Matches = append(selection.Matches, candidates[original].Matches...)
			selection.DuplicateChains = append(selection.DuplicateChains, candidates[original].DuplicateChains...)
			selection.DuplicateChains = append(selection.DuplicateChains, chainfuncsflow.Description(candidates[original].Chain.Chain))
		}
		selection.Matches = compactMatches(selection.Matches)
		sort.Strings(selection.DuplicateChains)
		selection.DuplicateChains = uniqueDescriptions(selection.DuplicateChains, chainfuncsflow.Description(main.Chain.Chain))
		result[index] = selection
	}
	return result, nil
}

// chainPlan preserves preset ordering while using the same primitive executor.
func (options Options) chainPlan() (chaindedup.Options, error) {
	if !options.Scheme.Valid() {
		return chaindedup.Options{}, fmt.Errorf("resultdedup: unsupported scheme %q", options.Scheme)
	}
	if options.Scheme != "" && options.Steps != nil {
		return chaindedup.Options{}, fmt.Errorf("resultdedup: choose either scheme or steps")
	}
	plan := chaindedup.Options{Scheme: chaindedup.QueryScheme(options.Scheme),
		Steps: options.Steps, IgnoreEndpointAPI: true}
	if options.Scheme == "" && options.Steps == nil {
		plan.Steps = []chaindedup.Step{chaindedup.StepExact, chaindedup.StepFunctionFlow}
	}
	if options.Scheme == SchemeFunctionFlow {
		plan.Scheme = ""
		plan.Steps = []chaindedup.Step{chaindedup.StepEntries, chaindedup.StepExact, chaindedup.StepFunctionFlow}
	}
	return plan, nil
}

// ResolveSteps returns the validated effective steps, including historical defaults.
func (options Options) ResolveSteps() ([]chaindedup.Step, error) {
	plan, err := options.chainPlan()
	if err != nil {
		return nil, err
	}
	return plan.ResolveSteps()
}
