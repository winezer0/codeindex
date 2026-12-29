package externalflow

import (
	"context"
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// receiverAliasValues follows existing reference and actual return-slot facts under the caller budget.
// Membership only establishes a possible mutation dependency, never reference equality or default state.
func (pass *materializer) receiverAliasValues(ctx context.Context, use *basetypes.Edge, value string) ([]string, error) {
	if use == nil || value == "" {
		return nil, nil
	}
	index, err := pass.receiverBindingFacts(ctx, use)
	if err != nil {
		return nil, err
	}
	queue, seen := []string{value}, map[string]bool{}
	var result []string
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		if err := pass.admit(use.From); err != nil {
			return nil, err
		}
		if pass.policy.ValuesMatchOwner == nil {
			continue
		}
		valid, err := pass.policy.ValuesMatchOwner(ctx, use.From, []string{current})
		if err != nil {
			return nil, err
		}
		if !valid {
			continue
		}
		result = append(result, current)
		references, err := pass.receiverReferenceAliases(ctx, use, current, index)
		if err != nil {
			return nil, err
		}
		queue = append(queue, references...)
		aliases, err := pass.returnedReceiverAliases(ctx, use, current)
		if err != nil {
			return nil, err
		}
		queue = append(queue, aliases...)
	}
	return result, nil
}

// receiverReferenceAliases retains possible pre-use reference bindings without asserting exact equality.
func (pass *materializer) receiverReferenceAliases(ctx context.Context, use *basetypes.Edge, value string, index *receiverBindingIndex) ([]string, error) {
	var result []string
	targets := append([]string{value}, index.objects[receiverBindingKey{use.From, value}]...)
	for _, target := range uniqueReceiverValues(targets) {
		for _, binding := range index.targets[receiverBindingKey{use.From, target}] {
			if binding.FilePath != use.SourceFile || binding.Meta[basetypes.MetaLoopDepth] == nil &&
				binding.StartLine > 0 && binding.StartCol > 0 && use.Line > 0 && use.SourceCol > 0 &&
				!beforePosition(binding.StartLine, binding.StartCol, use.Line, use.SourceCol) {
				continue
			}
			if err := pass.admit(use.From); err != nil {
				return nil, err
			}
			object, _ := binding.Meta[basetypes.MetaMemoryLocation].(string)
			objects := uniqueReceiverValues(append([]string{object}, basetypes.ValuePossibleObjects(binding.Meta)...))
			if target != value && !slices.Contains(objects, value) {
				continue
			}
			valid, err := pass.policy.ValuesMatchOwner(ctx, use.From, append([]string{binding.ID, target}, objects...))
			if err != nil {
				return nil, err
			}
			if !valid {
				continue
			}
			result = append(result, target)
			result = append(result, objects...)
		}
	}
	return uniqueReceiverValues(result), nil
}

// returnedReceiverAliases follows one exact call result to a parameter that the
// callee returns in the same slot, then maps that parameter to the actual input.
func (pass *materializer) returnedReceiverAliases(ctx context.Context, use *basetypes.Edge, value string) ([]string, error) {
	if use == nil || value == "" || pass.policy.Execution == nil || pass.policy.ValuesMatchOwner == nil {
		return nil, nil
	}
	if pass.receiverExecution == nil {
		pass.receiverExecution = newReceiverExecutionIndex(pass.policy.Execution)
	}
	index := pass.receiverExecution
	var aliases []string
	for _, binding := range index.returnsByValue[value] {
		fact := basetypes.DataflowFactFromEdge(binding)
		if binding.From == "" || fact.CallerCallable != use.From || !fact.HasReturnIndex || !receiverReturnBindingValid(binding) {
			continue
		}
		var site *basetypes.Edge
		for _, candidate := range index.callers[binding.From] {
			if candidate.call.From == use.From && candidate.call.To == binding.From && SameInvocation(candidate.call, binding) &&
				receiverExecutionCanAffectUse(candidate, use) {
				site = candidate.call
				break
			}
		}
		if site == nil {
			continue
		}
		for _, parameter := range index.returnAliases[binding.From][fact.ReturnIndex] {
			if err := pass.admit(use.From); err != nil {
				return nil, err
			}
			aliases = append(aliases, receiverArgumentSources(site, parameter, index)...)
		}
	}
	return uniqueReceiverValues(aliases), nil
}

// receiverReturnBindingValid accepts only a complete actual return occurrence.
func receiverReturnBindingValid(edge *basetypes.Edge) bool {
	fact := basetypes.DataflowFactFromEdge(edge)
	return edge != nil && edge.Kind == basetypes.EdgeReturnsTo && edge.From != "" && edge.To != "" &&
		fact.CallerCallable != "" && fact.CallSiteID != "" && fact.OccurrenceID != "" &&
		edge.SourceFile != "" && edge.Line > 0 && edge.SourceCol > 0 && fact.HasReturnIndex && fact.ReturnIndex >= 0
}
