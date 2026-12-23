package chaindedup

import "fmt"

// QueryScheme composes existing selectors without changing traversal or its budgets.
type QueryScheme string

const (
	QueryExact        QueryScheme = "exact"
	QueryEntries      QueryScheme = "entries"
	QueryCovered      QueryScheme = "covered"
	QueryFunctionFlow QueryScheme = "function_flow"
	QueryCompact      QueryScheme = "compact"
	QueryNearbyLine   QueryScheme = "nearby_line"
)

// Valid reports supported explicit result views; an empty scheme means no additional view.
func (scheme QueryScheme) Valid() bool {
	return scheme == "" || scheme == QueryExact || scheme == QueryEntries || scheme == QueryCovered || scheme == QueryFunctionFlow || scheme == QueryCompact || scheme == QueryNearbyLine
}

// QueryCandidate carries chain and entry facts from the same original observation.
type QueryCandidate struct {
	Candidate   Candidate
	Entry       EntryCandidate
	Incomplete  bool
	SinkLineMin int
	SinkLineMax int
}

// SelectQuery returns transient original indexes for provenance assembly.
// Alternatives must not be persisted as evidence; consumers store compact descriptions only.
// Incomplete observations never absorb or get absorbed by another observation.
func SelectQuery(candidates []QueryCandidate, scheme QueryScheme) ([]EntrySelection, error) {
	if !scheme.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedPolicy, scheme)
	}
	nearby := scheme == QueryNearbyLine
	if nearby {
		scheme = QueryEntries
	}
	entries := make([]EntryCandidate, len(candidates))
	groups := make([]EntrySelection, len(candidates))
	for index, candidate := range candidates {
		groups[index].Primary = index
		entries[index] = candidate.Entry
		entries[index].Incomplete = entries[index].Incomplete || candidate.Incomplete
		entries[index].GroupKey = queryBoundary(candidate, index)
		if candidate.Candidate.GroupKey == "" {
			entries[index].GroupKey = ""
		}
	}
	if scheme != "" && scheme != QueryExact && scheme != QueryCompact {
		groups = RetainEntries(entries)
	}
	if scheme == "" {
		return groups, nil
	}
	policy := RetentionExactChainDedup
	switch scheme {
	case QueryCovered:
		policy = RetentionCoveredPathDedup
	case QueryFunctionFlow:
		policy = RetentionFunctionFlowDedup
	case QueryCompact:
		policy = RetentionHighestConfidence
	}
	inputs := make([]Candidate, len(groups))
	for index, group := range groups {
		inputs[index] = candidates[group.Primary].Candidate
		inputs[index].GroupKey = queryBoundary(candidates[group.Primary], group.Primary)
	}
	retained, err := Retain(inputs, policy)
	if err != nil {
		return nil, err
	}
	owners := make(map[selectionIdentity]int, len(retained))
	result := make([]EntrySelection, len(retained))
	kept := make(map[int]bool, len(retained))
	for index, original := range retained {
		result[index] = groups[original]
		kept[original] = true
		if key, valid := candidateIdentity(inputs[original], policy); valid {
			owners[key] = index
		}
	}
	for index, group := range groups {
		if kept[index] {
			continue
		}
		owner, found := selectionOwner(inputs, inputs[index], policy, owners, retained)
		if !found {
			return nil, fmt.Errorf("chaindedup: missing retained owner for index %d", group.Primary)
		}
		result[owner].Alternatives = append(result[owner].Alternatives, group.Primary)
		result[owner].Alternatives = append(result[owner].Alternatives, group.Alternatives...)
	}
	if nearby {
		return retainNearbyLines(candidates, result), nil
	}
	return result, nil
}

// queryBoundary prevents complete and incomplete observations sharing a selection bucket.
func queryBoundary(candidate QueryCandidate, index int) string {
	if candidate.Incomplete || candidate.Entry.Incomplete {
		return fmt.Sprintf("incomplete:%d:%q", index, candidate.Candidate.GroupKey)
	}
	return fmt.Sprintf("complete:%q", candidate.Candidate.GroupKey)
}
