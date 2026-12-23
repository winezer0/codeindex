// Package resultdedup reconciles rule observations using shared query-chain identities.
package resultdedup

import (
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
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
	SinkLineMin     int
	SinkLineMax     int
	Entry           chaindedup.EntryCandidate
	Incomplete      bool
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
