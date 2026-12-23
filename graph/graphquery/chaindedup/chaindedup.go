// Package chaindedup provides deterministic chain deduplication and representative selection.
package chaindedup

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/contenthash"
)

// RetentionPolicy selects one chain identity policy per call.
// Entry representation selection is an explicit stage provided by RetainEntries.
type RetentionPolicy string

const (
	// RetentionSemanticDedup keeps one representative for each group and semantic path.
	RetentionSemanticDedup RetentionPolicy = "semantic_dedup"
	// RetentionCoveredPathDedup covers contiguous paths and uniquely owned direct operations.
	RetentionCoveredPathDedup RetentionPolicy = "covered_path_dedup"
	// RetentionNodeEdgeDedup deduplicates within each group by nodes and ordered edge kinds.
	RetentionNodeEdgeDedup RetentionPolicy = "node_edge_dedup"
	// RetentionExactChainDedup compares complete, occurrence-sensitive query chains.
	RetentionExactChainDedup RetentionPolicy = "exact_chain_dedup"
	// RetentionFunctionFlowDedup compares concrete function flow and endpoint API.
	RetentionFunctionFlowDedup RetentionPolicy = "function_flow_dedup"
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
	// Chain supplies authoritative facts for exact-chain and function-flow policies.
	Chain chainfuncsflow.Chain
	// OperationID is an optional caller-verified call occurrence, never an API or line alone.
	OperationID string
	// DirectOperation marks a syntax observation without a traversed path.
	DirectOperation bool
}

// selectionIdentity keeps the ownership group separate from the selected path identity.
type selectionIdentity struct {
	group string
	path  string
}

// ErrUnsupportedPolicy reports an unknown retention policy.
var ErrUnsupportedPolicy = errors.New("chaindedup: unsupported retention policy")

// Valid reports whether the retention policy is supported.
func (p RetentionPolicy) Valid() bool {
	return p == RetentionSemanticDedup || p == RetentionCoveredPathDedup || p == RetentionNodeEdgeDedup ||
		p == RetentionExactChainDedup || p == RetentionFunctionFlowDedup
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

// writeSequence encodes boundaries independently of delimiters inside caller identities.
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
	return retain(candidates, policy, nil)
}

// retain optionally records temporary output positions for callers assembling provenance.
func retain(candidates []Candidate, policy RetentionPolicy, owners map[selectionIdentity]int) ([]int, error) {
	if !policy.Valid() {
		return nil, ErrUnsupportedPolicy
	}
	var selected []int
	if policy == RetentionCoveredPathDedup {
		selected = retainCoverage(candidates)
	} else {
		selected = selectExact(candidates, policy)
	}
	sort.Slice(selected, func(i, j int) bool {
		return candidateOrder(candidates[selected[i]], selected[i], candidates[selected[j]], selected[j])
	})
	if policy == RetentionCoveredPathDedup {
		return coverDirectOperations(candidates, selected, owners), nil
	}
	if owners != nil {
		for index, original := range selected {
			if key, valid := candidateIdentity(candidates[original], policy); valid {
				owners[key] = index
			}
		}
	}
	return selected, nil
}

// selectExact chooses representatives while retaining inputs whose identity is unknown.
func selectExact(candidates []Candidate, policy RetentionPolicy) []int {
	selected := make(map[selectionIdentity]int, len(candidates))
	result := make([]int, 0, len(candidates))
	for index, candidate := range candidates {
		key, valid := candidateIdentity(candidate, policy)
		if !valid {
			result = append(result, index)
			continue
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

// PreferRepresentative ranks members of an already-proven equivalent group.
// It does not determine equivalence or discard independent chains.
func PreferRepresentative(candidate, current Candidate) bool {
	return preferred(candidate, current, RetentionExactChainDedup)
}

// preferred applies the selected policy's evidence and deterministic tie-breaking order.
func preferred(candidate, current Candidate, policy RetentionPolicy) bool {
	if policy == RetentionExactChainDedup || policy == RetentionFunctionFlowDedup {
		if confidence := compareConfidence(candidate.Confidence, current.Confidence); confidence != 0 {
			return confidence > 0
		}
		if candidateLength(candidate) != candidateLength(current) {
			return candidateLength(candidate) < candidateLength(current)
		}
		return stableKey(candidate) < stableKey(current)
	}
	if policy == RetentionNodeEdgeDedup {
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

// candidateOrder returns retained indexes in a stable caller-independent presentation order.
func candidateOrder(left Candidate, leftIndex int, right Candidate, rightIndex int) bool {
	if stableKey(left) != stableKey(right) {
		return stableKey(left) < stableKey(right)
	}
	if pathID := candidatePathID(left); pathID != candidatePathID(right) {
		return pathID < candidatePathID(right)
	}
	return leftIndex < rightIndex
}

// candidatePathID preserves the original policies' node and edge ordering for sorting.
func candidatePathID(candidate Candidate) string {
	if len(candidate.Edges) > 0 {
		return StrictPathID(candidate.Nodes, candidate.Edges)
	}
	return PathID(candidate.Nodes)
}

// candidateLength prefers caller-supplied lengths and otherwise counts the supplied facts.
func candidateLength(candidate Candidate) int {
	if candidate.PathLength > 0 {
		return candidate.PathLength
	}
	if len(candidate.Chain.Nodes) > 0 {
		return len(candidate.Chain.Nodes)
	}
	return len(NormalizeNodes(candidate.Nodes))
}

// stableKey uses authoritative chain facts when no caller ordering identity is supplied.
func stableKey(candidate Candidate) string {
	if candidate.StableKey != "" {
		return candidate.StableKey
	}
	if identity := chainfuncsflow.ExactKey(candidate.Chain); identity != "" {
		return candidate.GroupKey + "\x00" + identity
	}
	return candidate.GroupKey + "\x00" + PathID(candidate.Nodes)
}

// stateRank preserves known resolution strength without upgrading unknown states.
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

// compareConfidence treats non-finite values as weaker than valid confidence scores.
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
