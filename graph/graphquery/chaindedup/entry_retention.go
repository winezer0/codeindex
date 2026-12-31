package chaindedup

import (
	"slices"
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// EntryCandidate describes the entry-sensitive identity of one graph path.
type EntryCandidate struct {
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
	// GroupKey isolates caller-owned query/evidence contracts, not entry roots.
	GroupKey string
	// Occurrences identifies every ordered edge, including source positions and bindings.
	Occurrences []string
	// Incomplete prevents an incomplete path from absorbing another observation.
	Incomplete bool
}

// EntrySelection identifies one displayed path and equivalent entry alternatives.
type EntrySelection struct {
	Primary      int
	Alternatives []int
	// SinkLineMin/Max preserve compact nearby-line bounds across repeated reconciliation.
	SinkLineMin int
	SinkLineMax int
}

// retainEntries prefers explicit API entries, then longer equivalent paths, then confidence.
// Only a proven route prefix may cover a callable-rooted execution suffix.
func retainEntries(candidates []EntryCandidate) []EntrySelection {
	order := make([]int, len(candidates))
	for index := range candidates {
		order[index] = index
	}
	sort.SliceStable(order, func(i, j int) bool {
		return preferredEntry(candidates[order[i]], candidates[order[j]])
	})
	groups := make([]EntrySelection, 0, len(candidates))
	consumed := make(map[int]bool, len(candidates))
	for _, index := range order {
		candidate := candidates[index]
		if consumed[index] {
			continue
		}
		selection := EntrySelection{Primary: index}
		for otherIndex, other := range candidates {
			if otherIndex == index || consumed[otherIndex] || !equivalentRouteEntry(candidate, other) {
				continue
			}
			selection.Alternatives = append(selection.Alternatives, otherIndex)
			consumed[otherIndex] = true
		}
		groups = append(groups, selection)
		consumed[index] = true
	}
	groups = retainEntryCallableSuffixes(candidates, groups)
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
func equivalentRouteEntry(contract, event EntryCandidate) bool {
	if !isAPIEntry(contract) || contract.RootKind != basetypes.KindContract || !contract.Canonical || event.RootKind != basetypes.KindEvent ||
		!isAPIEntry(event) || contract.GroupKey != event.GroupKey || contract.Incomplete || event.Incomplete ||
		contract.FilePath == "" || event.FilePath == "" || contract.Line <= 0 || event.Line <= 0 ||
		!strings.EqualFold(contract.FilePath, event.FilePath) || contract.Line != event.Line ||
		contract.BindingKey == "" || contract.BindingKey != event.BindingKey ||
		len(contract.Nodes) < 2 || len(event.Nodes) < 2 || len(contract.Edges) == 0 || len(event.Edges) == 0 ||
		contract.Edges[0] != string(basetypes.EdgeRouteToHandler) || event.Edges[0] != string(basetypes.EdgeRouteToHandler) {
		return false
	}
	if len(contract.Occurrences) > 0 || len(event.Occurrences) > 0 {
		if len(contract.Occurrences) != len(contract.Edges) || len(event.Occurrences) != len(event.Edges) ||
			!equalEntryStrings(contract.Occurrences[1:], event.Occurrences[1:]) {
			return false
		}
	}
	return equalEntryStrings(contract.Nodes[1:], event.Nodes[1:]) && equalEntryStrings(contract.Edges, event.Edges)
}

// preferredEntry ranks representatives without making unrelated paths equivalent.
func preferredEntry(left, right EntryCandidate) bool {
	if isAPIEntry(left) != isAPIEntry(right) {
		return isAPIEntry(left)
	}
	if len(left.Edges) != len(right.Edges) {
		return len(left.Edges) > len(right.Edges)
	}
	if left.Canonical != right.Canonical {
		return left.Canonical
	}
	if left.Confidence != right.Confidence {
		return left.Confidence > right.Confidence
	}
	return left.StableKey < right.StableKey
}

// isAPIEntry requires an authoritative route projection rather than a display name.
func isAPIEntry(candidate EntryCandidate) bool {
	return !candidate.Incomplete && candidate.BindingKey != "" && len(candidate.Nodes) >= 2 &&
		len(candidate.Edges) == len(candidate.Nodes)-1 &&
		(candidate.RootKind == basetypes.KindContract || candidate.RootKind == basetypes.KindEvent) &&
		candidate.Edges[0] == string(basetypes.EdgeRouteToHandler)
}

// retainEntryCallableSuffixes attaches only suffixes with one unambiguous API owner.
// Two registered routes sharing a handler remain separate; their bare suffix also survives.
func retainEntryCallableSuffixes(candidates []EntryCandidate, groups []EntrySelection) []EntrySelection {
	removed := make(map[int]bool)
	for index, group := range groups {
		owner := -1
		for otherIndex, other := range groups {
			if !entryCoversCallable(candidates[other.Primary], candidates[group.Primary]) {
				continue
			}
			if owner >= 0 {
				owner = -1
				break
			}
			owner = otherIndex
		}
		if owner >= 0 {
			groups[owner].Alternatives = append(groups[owner].Alternatives, group.Primary)
			groups[owner].Alternatives = append(groups[owner].Alternatives, group.Alternatives...)
			removed[index] = true
		}
	}
	retained := make([]EntrySelection, 0, len(groups))
	for index, group := range groups {
		if !removed[index] {
			sort.Ints(group.Alternatives)
			retained = append(retained, group)
		}
	}
	return retained
}

// entryCoversCallable compares complete occurrence-sensitive execution suffixes.
func entryCoversCallable(route, callable EntryCandidate) bool {
	if !isAPIEntry(route) || !route.Canonical || callable.Incomplete ||
		route.GroupKey == "" || route.GroupKey != callable.GroupKey ||
		len(callable.Nodes) < 2 || len(callable.Edges) != len(callable.Nodes)-1 ||
		len(route.Occurrences) != len(route.Edges) || len(callable.Occurrences) != len(callable.Edges) {
		return false
	}
	switch callable.RootKind {
	case basetypes.KindFunction, basetypes.KindMethod, basetypes.KindClosure:
	default:
		return false
	}
	for _, identity := range callable.Occurrences {
		if identity == "" {
			return false
		}
	}
	for _, kind := range callable.Edges {
		if !slices.Contains(basetypes.FlowKinds(basetypes.FlowCall), basetypes.EdgeKind(kind)) {
			return false
		}
	}
	offset := len(route.Nodes) - len(callable.Nodes)
	if offset < 1 {
		return false
	}
	return equalEntryStrings(route.Nodes[offset:], callable.Nodes) && equalEntryStrings(route.Edges[offset:], callable.Edges) &&
		equalEntryStrings(route.Occurrences[offset:], callable.Occurrences)
}

// equalEntryStrings compares ordered semantic path components.
func equalEntryStrings(left, right []string) bool {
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
