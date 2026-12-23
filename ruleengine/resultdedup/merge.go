// Package resultdedup reconciles rule observations using shared query-chain identities.
package resultdedup

import (
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// Match retains rule provenance without transferring evidence ownership.
type Match struct {
	RuleID   string
	RuleName string
	RecordID string
}

// Candidate supplies caller-validated audit compatibility and immutable query facts.
// Rule IDs never enter chain identities; Category, Contract and Context are explicit boundaries.
type Candidate struct {
	SinkLineMin int
	SinkLineMax int
	Entry       chaindedup.EntryCandidate
	Incomplete  bool
	// OperationID is an exact parser-validated operation identity, never a line-only key.
	OperationID     string
	DirectOperation bool
	Chain           chaindedup.Candidate
	Category        string
	Contract        string
	Context         string
	ExactContext    string
	Matches         []Match
	DuplicateChains []string
}

// Selection refers to one unchanged input record; alternatives retain only descriptions and rules.
type Selection struct {
	SinkLineMin     int
	SinkLineMax     int
	Index           int
	Identity        string
	DuplicateChains []string
	Matches         []Match
}

// Merge performs exact deduplication followed by API-independent function-flow reconciliation.
// Missing compatibility or function facts keep observations independent rather than guessing.
func mergeLegacy(candidates []Candidate) ([]Selection, error) {
	inputs := make([]chaindedup.Candidate, len(candidates))
	for index, candidate := range candidates {
		inputs[index] = candidate.Chain
		inputs[index].GroupKey = groupIdentity(boundary(candidate, index), candidate.ExactContext)
	}
	exact, err := chaindedup.Deduplicate(inputs, chaindedup.RetentionExactChainDedup)
	if err != nil {
		return nil, err
	}
	stages := make([]Selection, len(exact))
	flowInputs := make([]chaindedup.Candidate, len(exact))
	exactOwners := make(map[string]int)
	for index, selected := range exact {
		candidate := inputs[selected.Index]
		identity := chainfuncsflow.ExactKey(candidate.Chain)
		stages[index] = Selection{Index: selected.Index, Identity: identity, DuplicateChains: selected.DuplicateChains}
		if identity != "" {
			exactOwners[groupIdentity(candidate.GroupKey, identity)] = index
		}
		flowInputs[index] = candidate
		flowInputs[index].GroupKey = boundary(candidates[selected.Index], selected.Index)
		flowInputs[index].Nodes = []string{fmt.Sprintf("independent:%d", selected.Index)}
		if flow, valid := chainfuncsflow.Project(candidate.Chain); valid && candidates[selected.Index].Contract != "" && candidates[selected.Index].Category != "" {
			stages[index].Identity = flow.Key(false)
			flowInputs[index].Nodes = []string{stages[index].Identity}
		}
	}
	for index, candidate := range candidates {
		key := chainfuncsflow.ExactKey(inputs[index].Chain)
		owner, exists := exactOwners[groupIdentity(inputs[index].GroupKey, key)]
		if exists && key != "" {
			stages[owner].Matches = append(stages[owner].Matches, candidate.Matches...)
			stages[owner].DuplicateChains = append(stages[owner].DuplicateChains, candidate.DuplicateChains...)
		}
	}
	for index, stage := range stages {
		if chainfuncsflow.ExactKey(inputs[stage.Index].Chain) == "" {
			stages[index].Matches = append([]Match(nil), candidates[stage.Index].Matches...)
			stages[index].DuplicateChains = append(stages[index].DuplicateChains, candidates[stage.Index].DuplicateChains...)
		}
	}
	selected := selectFunctionRepresentatives(flowInputs)
	return mergeSelections(selected, stages, flowInputs), nil
}

// selectFunctionRepresentatives ranks only candidates with the same proven flow identity.
func selectFunctionRepresentatives(inputs []chaindedup.Candidate) []chaindedup.Selection {
	owners := make(map[string]int)
	for index, candidate := range inputs {
		key := groupIdentity(candidate.GroupKey, candidate.Nodes[0])
		previous, exists := owners[key]
		if !exists || chaindedup.PreferRepresentative(candidate, inputs[previous]) {
			owners[key] = index
		}
	}
	indexes := make([]int, 0, len(owners))
	for _, index := range owners {
		indexes = append(indexes, index)
	}
	sort.Slice(indexes, func(i, j int) bool {
		left, right := inputs[indexes[i]], inputs[indexes[j]]
		if left.StableKey != right.StableKey {
			return left.StableKey < right.StableKey
		}
		leftIdentity := groupIdentity(left.GroupKey, left.Nodes[0])
		rightIdentity := groupIdentity(right.GroupKey, right.Nodes[0])
		if leftIdentity != rightIdentity {
			return leftIdentity < rightIdentity
		}
		return indexes[i] < indexes[j]
	})
	selected := make([]chaindedup.Selection, len(indexes))
	positions := make(map[string]int, len(indexes))
	for index, original := range indexes {
		selected[index].Index = original
		positions[groupIdentity(inputs[original].GroupKey, inputs[original].Nodes[0])] = index
	}
	for original, candidate := range inputs {
		index := positions[groupIdentity(candidate.GroupKey, candidate.Nodes[0])]
		if original != selected[index].Index {
			selected[index].DuplicateChains = append(selected[index].DuplicateChains, chainfuncsflow.Description(candidate.Chain))
		}
	}
	return selected
}

// mergeSelections preserves original representative indexes and merges display provenance only.
func mergeSelections(selected []chaindedup.Selection, stages []Selection, inputs []chaindedup.Candidate) []Selection {
	result := make([]Selection, len(selected))
	owners := make(map[string]int, len(selected))
	for index, item := range selected {
		result[index] = stages[item.Index]
		result[index].Matches = nil
		result[index].DuplicateChains = append([]string(nil), item.DuplicateChains...)
		owners[groupIdentity(inputs[item.Index].GroupKey, inputs[item.Index].Nodes[0])] = index
	}
	for index, stage := range stages {
		owner := owners[groupIdentity(inputs[index].GroupKey, inputs[index].Nodes[0])]
		result[owner].Matches = append(result[owner].Matches, stage.Matches...)
		result[owner].DuplicateChains = append(result[owner].DuplicateChains, stage.DuplicateChains...)
	}
	for index := range result {
		result[index].Matches = compactMatches(result[index].Matches)
		sort.Strings(result[index].DuplicateChains)
		result[index].DuplicateChains = uniqueDescriptions(result[index].DuplicateChains, chainfuncsflow.Description(inputs[selected[index].Index].Chain))
	}
	return result
}

// boundary keeps unknown compatibility private and never incorporates rule identity.
func boundary(candidate Candidate, index int) string {
	if candidate.Category == "" || candidate.Contract == "" {
		return fmt.Sprintf("independent:%d", index)
	}
	return groupIdentity(candidate.Chain.GroupKey, groupIdentity(candidate.Category, groupIdentity(candidate.Contract, candidate.Context)))
}

// groupIdentity length-prefixes boundaries to avoid delimiter collisions.
func groupIdentity(left, right string) string {
	return fmt.Sprintf("%d:%s%d:%s", len(left), left, len(right), right)
}

// compactMatches provides deterministic rule provenance without aggregating business records.
func compactMatches(matches []Match) []Match {
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].RuleID != matches[j].RuleID {
			return matches[i].RuleID < matches[j].RuleID
		}
		if matches[i].RecordID != matches[j].RecordID {
			return matches[i].RecordID < matches[j].RecordID
		}
		return matches[i].RuleName < matches[j].RuleName
	})
	var result []Match
	for _, match := range matches {
		if len(result) == 0 || result[len(result)-1] != match {
			result = append(result, match)
		}
	}
	return result
}

// uniqueDescriptions removes repeated alternatives and the retained chain's own description.
func uniqueDescriptions(descriptions []string, main string) []string {
	var result []string
	for _, description := range descriptions {
		if description != "" && description != main && (len(result) == 0 || result[len(result)-1] != description) {
			result = append(result, description)
		}
	}
	return result
}
