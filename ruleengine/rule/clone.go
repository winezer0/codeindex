package rule

import (
	"maps"
	"slices"
)

// Clone detaches all mutable definitions while preserving nil rule-set semantics.
func (input *RuleSet) Clone() *RuleSet {
	if input == nil {
		return nil
	}
	output := &RuleSet{Rules: slices.Clone(input.Rules), Sources: maps.Clone(input.Sources)}
	for index := range output.Rules {
		output.Rules[index] = output.Rules[index].Clone()
	}
	return output
}

// Clone returns a detached rule definition, including nested filters and test files.
func (current Rule) Clone() Rule {
	current.Languages = slices.Clone(current.Languages)
	current.Suffixes = slices.Clone(current.Suffixes)
	current.Sources = slices.Clone(current.Sources)
	current.Sinks = slices.Clone(current.Sinks)
	current.Sanitizers = slices.Clone(current.Sanitizers)
	current.Gadgets = slices.Clone(current.Gadgets)
	current.SourceFilters = cloneEndpointFilters(current.SourceFilters)
	current.SinkFilters = cloneEndpointFilters(current.SinkFilters)
	if current.EdgeFilters != nil {
		filters := *current.EdgeFilters
		filters.Kinds = slices.Clone(filters.Kinds)
		filters.Origins = slices.Clone(filters.Origins)
		current.EdgeFilters = &filters
	}
	current.TestCases = slices.Clone(current.TestCases)
	for caseIndex := range current.TestCases {
		current.TestCases[caseIndex].Files = slices.Clone(current.TestCases[caseIndex].Files)
	}
	return current
}

// cloneEndpointFilters detaches one optional endpoint constraint.
func cloneEndpointFilters(input *EndpointFilters) *EndpointFilters {
	if input == nil {
		return nil
	}
	output := *input
	output.Kinds = slices.Clone(input.Kinds)
	output.Packages = slices.Clone(input.Packages)
	return &output
}
