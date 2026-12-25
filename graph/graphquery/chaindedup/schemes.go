package chaindedup

import "fmt"

// QueryScheme composes existing selectors without changing traversal or its budgets.
type QueryScheme string

const (
	QueryConservative QueryScheme = "conservative"
	QueryBalanced     QueryScheme = "balanced"
	QueryAggressive   QueryScheme = "aggressive"
	QuerySemantic     QueryScheme = "semantic"

	QueryExact        QueryScheme = "exact"
	QueryEntries      QueryScheme = "entries"
	QueryCovered      QueryScheme = "covered"
	QueryFunctionFlow QueryScheme = "function_flow"
	QueryNearbyLine   QueryScheme = "nearby_line"
)

// Valid reports supported explicit result views; an empty scheme means no additional view.
func (scheme QueryScheme) Valid() bool {
	return scheme == QueryConservative || scheme == QueryBalanced || scheme == QueryAggressive || scheme == QuerySemantic || scheme == "" || scheme == QueryExact || scheme == QueryEntries || scheme == QueryCovered || scheme == QueryFunctionFlow || scheme == QueryNearbyLine
}

// Options selects a preset or explicitly ordered primitive steps.
// A non-nil Steps slice, including an empty slice, overrides the empty preset.
type Options struct {
	Scheme QueryScheme
	Steps  []Step
	// IgnoreEndpointAPI applies only to function-flow steps.
	IgnoreEndpointAPI bool
}

// ResolveSteps validates the whole plan before selecting any records.
func (options Options) ResolveSteps() ([]Step, error) {
	if !options.Scheme.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedPolicy, options.Scheme)
	}
	if options.Scheme != "" && options.Steps != nil {
		return nil, fmt.Errorf("chaindedup: choose either scheme or steps")
	}
	steps := options.Steps
	if steps == nil {
		switch options.Scheme {
		case QueryConservative:
			steps = []Step{StepEntries, StepExact}
		case QueryBalanced:
			steps = []Step{StepEntries, StepExact, StepCovered}
		case QueryAggressive:
			steps = []Step{StepEntries, StepExact, StepFunctionFlow, StepCovered, StepNearbyLine}
		case QuerySemantic:
			steps = []Step{StepSemantic}
		case QueryExact:
			steps = []Step{StepExact}
		case QueryEntries:
			steps = []Step{StepEntries, StepExact}
		case QueryCovered:
			steps = []Step{StepEntries, StepCovered}
		case QueryFunctionFlow:
			steps = []Step{StepEntries, StepFunctionFlow}
		case QueryNearbyLine:
			steps = []Step{StepEntries, StepExact, StepNearbyLine}
		}
	}
	for index, step := range steps {
		if !step.Valid() {
			return nil, fmt.Errorf("%w at step %d: %q", ErrUnsupportedPolicy, index, step)
		}
	}
	return append([]Step{}, steps...), nil
}

// Steps preserves omitted versus explicitly empty plans in configuration codecs.
type Steps []Step

// IsZero lets omitempty-aware codecs omit only an unspecified plan.
func (steps Steps) IsZero() bool { return steps == nil }
