// Package pathdedup provides deterministic semantic path retention.
package pathdedup

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/parser/contenthash"
)

// RetentionPolicy controls how semantic paths are retained.
type RetentionPolicy string

const (
	// RetentionAll keeps one representative for each group and semantic path.
	RetentionAll RetentionPolicy = "all"
	// RetentionBest keeps the best path for each group and endpoint pair.
	RetentionBest RetentionPolicy = "best"
	// RetentionConservative removes covered paths within the same semantic group.
	RetentionConservative RetentionPolicy = "conservative"
	// RetentionStrict deduplicates within each group by nodes and ordered edge kinds.
	RetentionStrict RetentionPolicy = "strict"
)

// Candidate is the policy-neutral input to path retention. Nodes are canonical
// node keys, not edge identifiers; callers may use graph node IDs or hydrated
// node identities when the IDs are not content-derived.
type Candidate struct {
	Nodes []string
	// GroupKey is the caller-owned boundary respected by every retention policy.
	GroupKey   string
	Confidence float64
	State      string
	Priority   int
	PathLength int
	StableKey  string
	Edges      []string
	Relations  []Relation
}

// selectionIdentity keeps the ownership group separate from the selected path identity.
type selectionIdentity struct {
	group string
	path  string
}

// ErrUnsupportedPolicy reports an unknown retention policy.
var ErrUnsupportedPolicy = errors.New("pathdedup: unsupported retention policy")

// Valid reports whether the retention policy is supported.
func (p RetentionPolicy) Valid() bool {
	return p == RetentionAll || p == RetentionBest || p == RetentionConservative || p == RetentionStrict
}

// CandidateBudget expands a display limit for retention while respecting a hard maximum.
func CandidateBudget(displayLimit, multiplier, maximum int) int {
	if displayLimit <= 0 || multiplier <= 0 || maximum <= 0 {
		return 0
	}
	if displayLimit > maximum/multiplier {
		return maximum
	}
	return displayLimit * multiplier
}

// PathID returns a collision-resistant ID for an ordered semantic node path.
func PathID(nodes []string) string {
	normalized := NormalizeNodes(nodes)
	if len(normalized) == 0 {
		return ""
	}
	digest := contenthash.New()
	for _, node := range normalized {
		fmt.Fprintf(digest, "%d:%s", len(node), node)
	}
	return "P:" + hex.EncodeToString(digest.Sum(nil))
}

// StrictPathID returns a short ID for an ordered node and edge-kind path.
func StrictPathID(nodes, edges []string) string {
	nodes = NormalizeNodes(nodes)
	if len(nodes) == 0 {
		return ""
	}
	digest := contenthash.New()
	writeSequence(digest, "nodes", nodes)
	writeSequence(digest, "edges", edges)
	encoded := hex.EncodeToString(digest.Sum(nil))
	return "S:" + encoded[:16]
}

func writeSequence(digest interface{ Write([]byte) (int, error) }, name string, values []string) {
	fmt.Fprintf(digest, "%d:%s:%d:", len(name), name, len(values))
	for _, value := range values {
		fmt.Fprintf(digest, "%d:%s", len(value), value)
	}
}

// NormalizeNodes removes empty nodes and adjacent repeated nodes.
func NormalizeNodes(nodes []string) []string {
	if len(nodes) == 0 {
		return nil
	}
	result := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node == "" || (len(result) > 0 && result[len(result)-1] == node) {
			continue
		}
		result = append(result, node)
	}
	return result
}

// ContainsConsecutive reports whether shorter is a proper contiguous subpath of longer.
func ContainsConsecutive(longer, shorter []string) bool {
	longer = NormalizeNodes(longer)
	shorter = NormalizeNodes(shorter)
	if len(shorter) == 0 || len(shorter) >= len(longer) {
		return false
	}
	for start := 0; start+len(shorter) <= len(longer); start++ {
		matched := true
		for offset := range shorter {
			if longer[start+offset] != shorter[offset] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// Retain returns the input indexes that survive the selected retention policy.
func Retain(candidates []Candidate, policy RetentionPolicy) ([]int, error) {
	if !policy.Valid() {
		return nil, ErrUnsupportedPolicy
	}
	var selected []int
	if policy == RetentionConservative {
		selected = retainCoverage(candidates)
	} else {
		selected = selectExact(candidates, policy)
	}
	sort.Slice(selected, func(i, j int) bool {
		return candidateOrder(candidates[selected[i]], selected[i], candidates[selected[j]], selected[j])
	})
	return selected, nil
}

func selectExact(candidates []Candidate, policy RetentionPolicy) []int {
	selected := make(map[selectionIdentity]int, len(candidates))
	result := make([]int, 0, len(candidates))
	for index, candidate := range candidates {
		nodes := NormalizeNodes(candidate.Nodes)
		if len(nodes) == 0 {
			result = append(result, index)
			continue
		}
		key := selectionIdentity{group: candidate.GroupKey, path: PathID(nodes)}
		switch policy {
		case RetentionAll:
			if len(candidate.Relations) > 0 {
				identities := make([]string, len(candidate.Relations))
				valid := len(candidate.Relations) == len(nodes)-1
				for index, relation := range candidate.Relations {
					identities[index] = relation.Identity
					valid = valid && relation.Identity != ""
				}
				if !valid {
					result = append(result, index)
					continue
				}
				key.path = StrictPathID(nodes, identities)
			}
		case RetentionBest:
			key.group, key.path = bestGroup(candidate, nodes), endpointKey(nodes)
		case RetentionStrict:
			key.path = StrictPathID(nodes, candidate.Edges)
		}
		if existing, ok := selected[key]; !ok || preferred(candidate, candidates[existing], policy) {
			selected[key] = index
		}
	}
	for _, index := range selected {
		result = append(result, index)
	}
	return result
}

func preferred(candidate, current Candidate, policy RetentionPolicy) bool {
	if policy == RetentionBest {
		if confidence := compareConfidence(candidate.Confidence, current.Confidence); confidence != 0 {
			return confidence > 0
		}
		if candidateLength(candidate) != candidateLength(current) {
			return candidateLength(candidate) < candidateLength(current)
		}
		return stableKey(candidate) < stableKey(current)
	}
	if policy == RetentionStrict {
		if confidence := compareConfidence(candidate.Confidence, current.Confidence); confidence != 0 {
			return confidence > 0
		}
		if state := stateRank(candidate.State) - stateRank(current.State); state != 0 {
			return state > 0
		}
		if candidate.Priority != current.Priority {
			return candidate.Priority < current.Priority
		}
		return stableKey(candidate) < stableKey(current)
	}
	if candidate.Priority != current.Priority {
		return candidate.Priority < current.Priority
	}
	if confidence := compareConfidence(candidate.Confidence, current.Confidence); confidence != 0 {
		return confidence > 0
	}
	if state := stateRank(candidate.State) - stateRank(current.State); state != 0 {
		return state > 0
	}
	return stableKey(candidate) < stableKey(current)
}

func candidateOrder(left Candidate, leftIndex int, right Candidate, rightIndex int) bool {
	if stableKey(left) != stableKey(right) {
		return stableKey(left) < stableKey(right)
	}
	if pathID := candidatePathID(left); pathID != candidatePathID(right) {
		return pathID < candidatePathID(right)
	}
	return leftIndex < rightIndex
}

func candidatePathID(candidate Candidate) string {
	if len(candidate.Edges) > 0 {
		return StrictPathID(candidate.Nodes, candidate.Edges)
	}
	return PathID(candidate.Nodes)
}

func bestGroup(candidate Candidate, nodes []string) string {
	if candidate.GroupKey != "" {
		return candidate.GroupKey
	}
	return endpointKey(nodes)
}

func endpointKey(nodes []string) string {
	if len(nodes) == 0 {
		return ""
	}
	return nodes[0] + "\x00" + nodes[len(nodes)-1]
}

func candidateLength(candidate Candidate) int {
	if candidate.PathLength > 0 {
		return candidate.PathLength
	}
	return len(NormalizeNodes(candidate.Nodes))
}

func stableKey(candidate Candidate) string {
	if candidate.StableKey != "" {
		return candidate.StableKey
	}
	return candidate.GroupKey + "\x00" + PathID(candidate.Nodes)
}

func stateRank(state string) int {
	switch state {
	case string(basetypes.QueryStateResolved):
		return 3
	case string(basetypes.QueryStatePotential):
		return 2
	case string(basetypes.QueryStateUnresolved):
		return 1
	default:
		return 0
	}
}

func compareConfidence(left, right float64) int {
	if math.IsNaN(left) || math.IsInf(left, 0) {
		left = -1
	}
	if math.IsNaN(right) || math.IsInf(right, 0) {
		right = -1
	}
	if left > right {
		return 1
	}
	if left < right {
		return -1
	}
	return 0
}
