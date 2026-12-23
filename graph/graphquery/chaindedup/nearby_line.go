package chaindedup

import (
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// NearbyLineMaxSpan limits the full sink-line interval, not adjacent links in a cluster.
const NearbyLineMaxSpan = 5

// nearbyItem carries immutable original-index groups and validated clustering facts.
type nearbyItem struct {
	group   EntrySelection
	key     string
	minimum int
	maximum int
}

// retainNearbyLines reconciles only known, compatible concrete flows within a bounded interval.
func retainNearbyLines(candidates []QueryCandidate, groups []EntrySelection) []EntrySelection {
	items := make([]nearbyItem, 0, len(groups))
	for _, group := range groups {
		item := nearbyGroup(candidates, group)
		if item.key == "" && len(group.Alternatives) > 0 && groupHasSavedRange(candidates, group) {
			for _, original := range append([]int{group.Primary}, group.Alternatives...) {
				items = append(items, nearbyGroup(candidates, EntrySelection{Primary: original}))
			}
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		left, right := items[i], items[j]
		if left.key != right.key {
			return left.key < right.key
		}
		if left.minimum != right.minimum {
			return left.minimum < right.minimum
		}
		if left.maximum != right.maximum {
			return left.maximum < right.maximum
		}
		return candidateOrder(candidates[left.group.Primary].Candidate, left.group.Primary, candidates[right.group.Primary].Candidate, right.group.Primary)
	})
	clusters := make([]nearbyItem, 0, len(items))
	for _, item := range items {
		last := len(clusters) - 1
		if last < 0 || item.key == "" || clusters[last].key != item.key || max(clusters[last].maximum, item.maximum)-clusters[last].minimum > NearbyLineMaxSpan {
			clusters = append(clusters, item)
			continue
		}
		previous := &clusters[last]
		previous.maximum = max(previous.maximum, item.maximum)
		if preferNearby(candidates[item.group.Primary], candidates[previous.group.Primary]) {
			previous.group, item.group = item.group, previous.group
		}
		previous.group.Alternatives = append(previous.group.Alternatives, item.group.Primary)
		previous.group.Alternatives = append(previous.group.Alternatives, item.group.Alternatives...)
	}
	result := make([]EntrySelection, len(clusters))
	for index, cluster := range clusters {
		result[index] = cluster.group
		primary := candidates[cluster.group.Primary]
		result[index].SinkLineMin, result[index].SinkLineMax = primary.SinkLineMin, primary.SinkLineMax
		if cluster.key != "" {
			result[index].SinkLineMin, result[index].SinkLineMax = cluster.minimum, cluster.maximum
		}
		sort.Ints(result[index].Alternatives)
	}
	sort.SliceStable(result, func(i, j int) bool {
		return candidateOrder(candidates[result[i].Primary].Candidate, result[i].Primary, candidates[result[j].Primary].Candidate, result[j].Primary)
	})
	return result
}

// groupHasSavedRange identifies prior compact history that must not be discarded by exact selection.
func groupHasSavedRange(candidates []QueryCandidate, group EntrySelection) bool {
	for _, index := range append([]int{group.Primary}, group.Alternatives...) {
		if candidates[index].SinkLineMin != 0 || candidates[index].SinkLineMax != 0 {
			return true
		}
	}
	return false
}

// nearbyGroup includes prior interval bounds from every exact entry alternative.
func nearbyGroup(candidates []QueryCandidate, group EntrySelection) nearbyItem {
	item := nearbyFacts(candidates[group.Primary])
	item.group = group
	for _, original := range group.Alternatives {
		other := nearbyFacts(candidates[original])
		// The preceding entry/exact stage has already proved representation equivalence.
		if item.key == "" || other.key == "" {
			item.key = ""
			return item
		}
		item.minimum, item.maximum = min(item.minimum, other.minimum), max(item.maximum, other.maximum)
	}
	if item.maximum-item.minimum > NearbyLineMaxSpan {
		item.key = ""
	}
	return item
}

// nearbyFacts excludes unknown source positions, function ownership and incomplete observations.
func nearbyFacts(candidate QueryCandidate) nearbyItem {
	result := nearbyItem{}
	chain := candidate.Candidate.Chain
	if candidate.Incomplete || candidate.Entry.Incomplete || candidate.Candidate.GroupKey == "" || len(chain.Edges) == 0 || chainfuncsflow.ExactKey(chain) == "" {
		return result
	}
	flow, valid := chainfuncsflow.Project(chain)
	if !valid {
		return result
	}
	source, sink := chain.Nodes[0], chain.Nodes[len(chain.Nodes)-1]
	if sink.Position.File != sink.Owner.Position.File {
		return result
	}
	result.minimum, result.maximum = candidate.SinkLineMin, candidate.SinkLineMax
	if result.minimum == 0 && result.maximum == 0 {
		result.minimum, result.maximum = sink.Position.Line, sink.Position.Line
	}
	if result.minimum <= 0 || result.maximum < result.minimum || result.maximum-result.minimum > NearbyLineMaxSpan || sink.Position.Line < result.minimum || sink.Position.Line > result.maximum {
		return nearbyItem{}
	}
	result.key = fmt.Sprintf("%q:%q:%q:%q:%d:%d:%q", candidate.Candidate.GroupKey, candidate.Candidate.State, source.ID, source.Position.File, source.Position.Line, source.Position.Column, flow.Key(false))
	return result
}

// preferNearby favors explicit API entries and longer chains before native evidence ranking.
func preferNearby(left, right QueryCandidate) bool {
	if isAPIEntry(left.Entry) != isAPIEntry(right.Entry) {
		return isAPIEntry(left.Entry)
	}
	if candidateLength(left.Candidate) != candidateLength(right.Candidate) {
		return candidateLength(left.Candidate) > candidateLength(right.Candidate)
	}
	return preferred(left.Candidate, right.Candidate, RetentionExactChainDedup)
}
