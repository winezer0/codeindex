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

// Candidate supplies immutable query facts and the normalized vulnerability category.
// Rule metadata and query provenance never enter chain identities.
type Candidate struct {
	SinkLineMin     int
	SinkLineMax     int
	Entry           chaindedup.EntryCandidate
	Incomplete      bool
	Chain           chaindedup.Candidate
	Category        string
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

// boundary adds only the vulnerability category to the shared flow comparison.
func boundary(candidate Candidate, index int) string {
	if candidate.Category == "" {
		return fmt.Sprintf("independent:%d", index)
	}
	return fmt.Sprintf("category:%q", candidate.Category)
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
