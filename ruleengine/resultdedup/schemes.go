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
	SchemeOperation    Scheme = "operation"
	SchemeNearbyLine   Scheme = "nearby_line"
)

// Valid accepts explicit schemes and the unchanged default.
func (scheme Scheme) Valid() bool {
	return scheme == "" || scheme == SchemeExact || scheme == SchemeEntries || scheme == SchemeCovered || scheme == SchemeFunctionFlow || scheme == SchemeOperation || scheme == SchemeNearbyLine
}

// Merge reconciles compatible observations and aggregates provenance only.
// At most one explicit scheme may be supplied; omission preserves existing callers' default.
func Merge(candidates []Candidate, schemes ...Scheme) ([]Selection, error) {
	var scheme Scheme
	if len(schemes) > 1 {
		return nil, fmt.Errorf("resultdedup: at most one scheme is allowed")
	}
	if len(schemes) == 1 {
		scheme = schemes[0]
	}
	if !scheme.Valid() {
		return nil, fmt.Errorf("resultdedup: unsupported scheme %q", scheme)
	}
	if scheme == "" {
		return mergeLegacy(candidates)
	}
	queryScheme := chaindedup.QueryScheme(scheme)
	if scheme == SchemeOperation || scheme == SchemeFunctionFlow {
		queryScheme = chaindedup.QueryEntries
	}
	inputs := make([]chaindedup.QueryCandidate, len(candidates))
	for index, candidate := range candidates {
		chain := candidate.Chain
		chain.GroupKey = boundary(candidate, index)
		// Anchor ranges describe rule matches, not query-chain identity.
		inputs[index] = chaindedup.QueryCandidate{Candidate: chain, Entry: candidate.Entry, Incomplete: candidate.Incomplete, SinkLineMin: candidate.SinkLineMin, SinkLineMax: candidate.SinkLineMax}
	}
	groups, err := chaindedup.SelectQuery(inputs, queryScheme)
	if err != nil {
		return nil, err
	}
	if scheme == SchemeFunctionFlow {
		groups, err = reconcileFunctions(groups, candidates)
		if err != nil {
			return nil, err
		}
	}
	if scheme == SchemeOperation {
		groups = reconcileOperations(groups, candidates)
	}
	result := make([]Selection, len(groups))
	for index, group := range groups {
		main := candidates[group.Primary]
		selection := Selection{Index: group.Primary, Identity: chainfuncsflow.ExactKey(main.Chain.Chain)}
		selection.SinkLineMin, selection.SinkLineMax = group.SinkLineMin, group.SinkLineMax
		if scheme == SchemeFunctionFlow {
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

// reconcileFunctions reuses native retention within identical API-independent concrete flows.
func reconcileFunctions(groups []chaindedup.EntrySelection, candidates []Candidate) ([]chaindedup.EntrySelection, error) {
	owners := make(map[string]int)
	result := make([]chaindedup.EntrySelection, 0, len(groups))
	for _, group := range groups {
		candidate := candidates[group.Primary]
		flow, valid := chainfuncsflow.Project(candidate.Chain.Chain)
		if !valid || candidate.Incomplete || candidate.Entry.Incomplete || candidate.Category == "" || candidate.Contract == "" {
			result = append(result, group)
			continue
		}
		key := groupIdentity(boundary(candidate, group.Primary), flow.Key(false))
		owner, exists := owners[key]
		if !exists {
			owners[key] = len(result)
			result = append(result, group)
			continue
		}
		previous := result[owner]
		choices := []chaindedup.Candidate{candidates[previous.Primary].Chain, candidate.Chain}
		for index := range choices {
			choices[index].Nodes = []string{key}
			choices[index].GroupKey = key
		}
		retained, err := chaindedup.Retain(choices, chaindedup.RetentionHighestConfidence)
		if err != nil {
			return nil, err
		}
		if retained[0] == 1 {
			previous, group = group, previous
		}
		previous.Alternatives = append(previous.Alternatives, group.Primary)
		previous.Alternatives = append(previous.Alternatives, group.Alternatives...)
		result[owner] = previous
	}
	return result, nil
}

// reconcileOperations covers direct syntax only when exactly one retained chain owns the operation.
// Different real execution branches remain independent; ambiguous direct records remain visible.
func reconcileOperations(groups []chaindedup.EntrySelection, candidates []Candidate) []chaindedup.EntrySelection {
	owners := make(map[string][]int)
	for index, group := range groups {
		candidate := candidates[group.Primary]
		if candidate.OperationID == "" || candidate.DirectOperation || candidate.Incomplete || candidate.Entry.Incomplete || chainfuncsflow.ExactKey(candidate.Chain.Chain) == "" {
			continue
		}
		key := groupIdentity(boundary(candidate, group.Primary), candidate.OperationID)
		owners[key] = append(owners[key], index)
	}
	removed := make(map[int]bool)
	for index, group := range groups {
		candidate := candidates[group.Primary]
		if !candidate.DirectOperation || candidate.OperationID == "" || candidate.Incomplete || candidate.Entry.Incomplete {
			continue
		}
		matches := owners[groupIdentity(boundary(candidate, group.Primary), candidate.OperationID)]
		if len(matches) != 1 {
			continue
		}
		owner := matches[0]
		groups[owner].Alternatives = append(groups[owner].Alternatives, group.Primary)
		groups[owner].Alternatives = append(groups[owner].Alternatives, group.Alternatives...)
		removed[index] = true
	}
	result := make([]chaindedup.EntrySelection, 0, len(groups))
	for index, group := range groups {
		if !removed[index] {
			result = append(result, group)
		}
	}
	return result
}
