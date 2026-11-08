package finding

import (
	"slices"

	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

type occurrenceTemplates struct {
	unmatched []*Finding
	anchored  []*Finding
	bindings  map[[2]int]*Finding
}

// FromCode preserves text that could not be bound and projects each independent occurrence flow.
func FromCode(current *rule.Rule, matches []codematch.Match, execution codegraph.Execution, cause error) []*Finding {
	templates := prepareTemplates(current, matches, execution.Prepared)
	result := templates.unmatched
	for _, flow := range execution.Flows {
		start := codeEndpoint(execution.Prepared.Sources, flow.SourceIndex, templates)
		end := codeEndpoint(execution.Prepared.Sinks, flow.SinkIndex, templates)
		if flow.Pair != nil {
			// Paired CODE findings retain the sink occurrence's source location.
			start.Template = nil
		}
		for _, candidate := range flow.Candidates.Items {
			result = append(result, Project(Projection{Rule: current, Candidate: candidate, Source: start, Sink: end}))
		}
	}
	if len(execution.Flows) == 0 {
		return append(result, templates.anchored...)
	}
	if cause != nil {
		result = retainUnrepresented(result, templates.anchored)
	}
	return result
}

// prepareTemplates maps occurrence bindings without repeating source-range or slot resolution.
func prepareTemplates(current *rule.Rule, matches []codematch.Match, prepared codegraph.Prepared) occurrenceTemplates {
	result := occurrenceTemplates{bindings: make(map[[2]int]*Finding)}
	for index, match := range matches {
		text := FromText(current, match)
		if index >= len(prepared.Occurrences) || !prepared.Occurrences[index].Processed {
			result.unmatched = append(result.unmatched, text)
			continue
		}
		occurrence := prepared.Occurrences[index]
		if len(occurrence.Bindings) == 0 {
			applyBinding(text, occurrence.Resolution, nil)
			result.unmatched = append(result.unmatched, text)
			continue
		}
		before, unbound := len(result.anchored), false
		for bindingIndex, binding := range occurrence.Bindings {
			if slices.Contains(occurrence.ExcludedBindings, bindingIndex) {
				continue
			}
			if binding.TraversalNodeID == "" && (current.GetMode() != rule.ModeTF || binding.CarrierNodeID == "") {
				unbound = true
				continue
			}
			anchored := Clone(text)
			applyBinding(anchored, occurrence.Resolution, &binding)
			result.bindings[[2]int{index, bindingIndex}] = anchored
			result.anchored = append(result.anchored, anchored)
		}
		if unbound && len(result.anchored) == before {
			applyBinding(text, occurrence.Resolution, nil)
			result.unmatched = append(result.unmatched, text)
		}
	}
	return result
}

// codeEndpoint retains each global occurrence index while flow candidates use local indexes.
func codeEndpoint(endpoints []codegraph.Endpoint, index int, templates occurrenceTemplates) Endpoint {
	if index < 0 || index >= len(endpoints) {
		return Endpoint{}
	}
	endpoint := endpoints[index]
	return Endpoint{Node: endpoint.Node, Template: templates.bindings[[2]int{endpoint.MatchIndex, endpoint.BindingIndex}]}
}

// retainUnrepresented keeps partial anchored text when execution failed before producing its candidate.
func retainUnrepresented(findings, anchored []*Finding) []*Finding {
	for _, original := range anchored {
		represented := slices.ContainsFunc(findings, func(value *Finding) bool {
			return SameTextOccurrence(value, original)
		})
		if !represented {
			retained := Clone(original)
			appendGapCodes(retained, []string{QueryIncompleteCode})
			findings = append(findings, retained)
		}
	}
	return findings
}

// SameTextOccurrence compares exact ranges and roles without merging independent occurrences.
func SameTextOccurrence(left, right *Finding) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.FilePath == right.FilePath && left.StartLine == right.StartLine && left.EndLine == right.EndLine && left.StartColumn == right.StartColumn && left.EndColumn == right.EndColumn && left.PatternUsed == right.PatternUsed && left.AnchorRole == right.AnchorRole
}
