// Package entrydedup merges equivalent runtime-entry path projections.
package entrydedup

import (
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Candidate describes the entry-sensitive identity of one graph path.
type Candidate struct {
	RootID     string
	RootKind   basetypes.NodeKind
	FilePath   string
	Line       int
	Nodes      []string
	Edges      []string
	Confidence float64
	StableKey  string
	BindingKey string
	Canonical  bool
}

// Selection identifies one displayed path and equivalent entry alternatives.
type Selection struct {
	Primary      int
	Alternatives []int
}

// Retain merges equivalent route events into their contract-backed path.
func Retain(candidates []Candidate) []Selection {
	groups := make([]Selection, 0, len(candidates))
	consumed := make(map[int]bool, len(candidates))
	for index, candidate := range candidates {
		if consumed[index] || candidate.RootKind != basetypes.KindContract || !candidate.Canonical || candidate.BindingKey == "" {
			continue
		}
		selection := Selection{Primary: index}
		for otherIndex, other := range candidates {
			if consumed[otherIndex] || other.RootKind != basetypes.KindEvent || !equivalentRouteEntry(candidate, other) {
				continue
			}
			selection.Alternatives = append(selection.Alternatives, otherIndex)
			consumed[otherIndex] = true
		}
		groups = append(groups, selection)
		consumed[index] = true
	}
	for index := range candidates {
		if !consumed[index] {
			groups = append(groups, Selection{Primary: index})
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		left, right := candidates[groups[i].Primary], candidates[groups[j].Primary]
		if left.StableKey != right.StableKey {
			return left.StableKey < right.StableKey
		}
		return groups[i].Primary < groups[j].Primary
	})
	return groups
}

// equivalentRouteEntry verifies a shared registration and execution suffix.
func equivalentRouteEntry(contract, event Candidate) bool {
	if contract.FilePath == "" || event.FilePath == "" || contract.Line <= 0 || event.Line <= 0 ||
		!strings.EqualFold(contract.FilePath, event.FilePath) || contract.Line != event.Line ||
		contract.BindingKey == "" || contract.BindingKey != event.BindingKey ||
		len(contract.Nodes) < 2 || len(event.Nodes) < 2 || len(contract.Edges) == 0 || len(event.Edges) == 0 ||
		contract.Edges[0] != string(basetypes.EdgeRouteToHandler) || event.Edges[0] != string(basetypes.EdgeRouteToHandler) {
		return false
	}
	return equalStrings(contract.Nodes[1:], event.Nodes[1:]) && equalStrings(contract.Edges, event.Edges)
}

// equalStrings compares ordered semantic path components.
func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
