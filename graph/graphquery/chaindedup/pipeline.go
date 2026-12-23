package chaindedup

import (
	"fmt"
	"slices"
	"sort"
)

// Step names one primitive operation, without implicit preprocessing.
type Step string

const (
	StepEntries      Step = "entries"
	StepSemantic     Step = "semantic"
	StepExact        Step = "exact"
	StepCovered      Step = "covered"
	StepFunctionFlow Step = "function_flow"
	StepNearbyLine   Step = "nearby_line"
)

// Valid reports whether a step is supported by the shared chain executor.
func (step Step) Valid() bool {
	return step == StepEntries || step == StepSemantic || step == StepExact ||
		step == StepCovered || step == StepFunctionFlow || step == StepNearbyLine
}

// QueryCandidate carries immutable chain and entry facts for one observation.
type QueryCandidate struct {
	Candidate   Candidate
	Entry       EntryCandidate
	Incomplete  bool
	SinkLineMin int
	SinkLineMax int
}

// DeduplicateChains runs primitive steps in caller order and returns original indexes.
// Alternatives are transient provenance. No step reconstructs evidence or splits a prior group.
func DeduplicateChains(candidates []QueryCandidate, options Options) ([]EntrySelection, error) {
	steps, err := options.ResolveSteps()
	if err != nil {
		return nil, err
	}
	// Identity caches belong exclusively to this invocation, even when inputs are reused.
	inputs := append([]QueryCandidate(nil), candidates...)
	groups := make([]EntrySelection, len(inputs))
	for index := range inputs {
		inputs[index].Candidate.identities = &chainIdentities{}
		inputs[index].Candidate.ignoreEndpointAPI = options.IgnoreEndpointAPI
		groups[index] = EntrySelection{Primary: index,
			SinkLineMin: inputs[index].SinkLineMin, SinkLineMax: inputs[index].SinkLineMax}
	}
	for _, step := range steps {
		switch step {
		case StepNearbyLine:
			groups = retainNearbyLines(inputs, groups)
		case StepEntries:
			entries := make([]EntryCandidate, len(groups))
			for index, group := range groups {
				candidate := inputs[group.Primary]
				entries[index] = candidate.Entry
				entries[index].Incomplete = candidate.Incomplete || candidate.Entry.Incomplete
				if candidate.Candidate.GroupKey != "" {
					entries[index].GroupKey = queryBoundary(candidate, group.Primary)
				} else {
					entries[index].GroupKey = ""
				}
			}
			groups = composeSelections(groups, RetainEntries(entries))
		default:
			var selected []EntrySelection
			selected, err = selectChainStep(inputs, groups, step)
			if err != nil {
				return nil, err
			}
			groups = composeSelections(groups, selected)
		}
	}
	return groups, nil
}

// selectChainStep delegates identity and coverage proofs to the existing retention engine.
func selectChainStep(candidates []QueryCandidate, groups []EntrySelection, step Step) ([]EntrySelection, error) {
	policy := RetentionExactChainDedup
	switch step {
	case StepSemantic:
		policy = RetentionSemanticDedup
	case StepCovered:
		policy = RetentionCoveredPathDedup
	case StepFunctionFlow:
		policy = RetentionFunctionFlowDedup
	}
	inputs := make([]Candidate, len(groups))
	for index, group := range groups {
		candidate := candidates[group.Primary]
		inputs[index] = candidate.Candidate
		if inputs[index].GroupKey == "" {
			inputs[index].OperationID = ""
		}
		inputs[index].GroupKey = queryBoundary(candidate, group.Primary)
	}
	if step == StepCovered {
		protectAmbiguousEntries(candidates, groups, inputs)
	}
	owners := make(map[selectionIdentity]int)
	retained, err := retain(inputs, policy, owners)
	if err != nil {
		return nil, err
	}
	result := make([]EntrySelection, len(retained))
	kept := make(map[int]bool, len(retained))
	for index, original := range retained {
		result[index].Primary = original
		kept[original] = true
	}
	for index := range inputs {
		if kept[index] {
			continue
		}
		owner, found := selectionOwner(inputs, inputs[index], policy, owners, retained)
		if !found {
			return nil, fmt.Errorf("chaindedup: missing retained owner for index %d", groups[index].Primary)
		}
		result[owner].Alternatives = append(result[owner].Alternatives, index)
	}
	if step == StepCovered {
		result = coverOperationSelections(inputs, result)
	}
	return result, nil
}

// composeSelections maps local stage indexes to original representatives and compact history.
func composeSelections(previous, selected []EntrySelection) []EntrySelection {
	result := make([]EntrySelection, len(selected))
	for index, group := range selected {
		main := previous[group.Primary]
		result[index] = main
		result[index].Alternatives = append([]int(nil), main.Alternatives...)
		for _, alternative := range group.Alternatives {
			other := previous[alternative]
			result[index].Alternatives = append(result[index].Alternatives, other.Primary)
			result[index].Alternatives = append(result[index].Alternatives, other.Alternatives...)
			result[index].SinkLineMin = mergeMinimum(result[index].SinkLineMin, other.SinkLineMin)
			result[index].SinkLineMax = max(result[index].SinkLineMax, other.SinkLineMax)
		}
		sort.Ints(result[index].Alternatives)
		result[index].Alternatives = slices.Compact(result[index].Alternatives)
	}
	return result
}

// mergeMinimum preserves the earliest known compact bound without inventing a line.
func mergeMinimum(left, right int) int {
	if left == 0 {
		return right
	}
	if right == 0 {
		return left
	}
	return min(left, right)
}

// queryBoundary isolates each incomplete observation throughout the full pipeline.
func queryBoundary(candidate QueryCandidate, index int) string {
	if candidate.Incomplete || candidate.Entry.Incomplete {
		return fmt.Sprintf("incomplete:%d:%q", index, candidate.Candidate.GroupKey)
	}
	return fmt.Sprintf("complete:%q", candidate.Candidate.GroupKey)
}

// protectAmbiguousEntries prevents generic coverage from undoing entry ownership boundaries.
// Binding IDs stay transient and are never added to a chain's semantic identity.
func protectAmbiguousEntries(candidates []QueryCandidate, groups []EntrySelection, inputs []Candidate) {
	paths := make([]coveragePath, len(inputs))
	for index, group := range groups {
		entry := candidates[group.Primary].Entry
		if isAPIEntry(entry) {
			inputs[index].entryBinding = entry.BindingKey
		}
		paths[index] = prepareCoverage(inputs[index])
	}
	blocked := make([]bool, len(inputs))
	for index := range inputs {
		binding := ""
		for owner := range inputs {
			if index == owner || inputs[owner].entryBinding == "" || !covers(inputs[owner], paths[owner], inputs[index], paths[index]) {
				continue
			}
			if binding != "" && binding != inputs[owner].entryBinding {
				blocked[index] = true
				break
			}
			binding = inputs[owner].entryBinding
		}
	}
	for index := range inputs {
		inputs[index].blockAPICoverage = blocked[index]
	}
}

// coverOperationSelections shares direct-hit provenance with every precise surviving operation owner.
// Only transient alternative indexes are shared; independent paths and their evidence stay separate.
func coverOperationSelections(inputs []Candidate, groups []EntrySelection) []EntrySelection {
	owners := make(map[selectionIdentity][]int)
	for index, group := range groups {
		owner := inputs[group.Primary]
		if !owner.DirectOperation && owner.OperationID != "" && exactChainKey(owner) != "" {
			owners[operationKey(owner)] = append(owners[operationKey(owner)], index)
		}
	}
	removed := make([]bool, len(groups))
	for index, group := range groups {
		direct := inputs[group.Primary]
		if !directHit(direct) {
			continue
		}
		for _, owner := range owners[operationKey(direct)] {
			groups[owner].Alternatives = append(groups[owner].Alternatives, group.Primary)
			groups[owner].Alternatives = append(groups[owner].Alternatives, group.Alternatives...)
			removed[index] = true
		}
	}
	result := make([]EntrySelection, 0, len(groups))
	for index, group := range groups {
		if !removed[index] {
			result = append(result, group)
		}
	}
	return result
}
