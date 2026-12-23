package chaindedup

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// Selection points to one unchanged input chain and stores only alternate chain descriptions.
// Descriptions are lossy display metadata, not an evidence map or a replacement path.
type Selection struct {
	Index           int
	DuplicateChains []string
}

// Deduplicate uses the same retention engine as Retain and attaches compact alternate descriptions.
// Temporary lookup tables are discarded; no duplicate indexes or rewritten evidence escape.
func Deduplicate(candidates []Candidate, policy RetentionPolicy) ([]Selection, error) {
	indexes, err := Retain(candidates, policy)
	if err != nil {
		return nil, err
	}
	result := make([]Selection, len(indexes))
	retained := make(map[int]bool, len(indexes))
	owners := make(map[selectionIdentity]int, len(indexes))
	for index, original := range indexes {
		result[index].Index = original
		retained[original] = true
		if key, valid := candidateIdentity(candidates[original], policy); valid {
			owners[key] = index
		}
	}
	for index, candidate := range candidates {
		if retained[index] {
			continue
		}
		owner, found := selectionOwner(candidates, candidate, policy, owners, indexes)
		if found {
			appendDescription(&result[owner], candidates[result[owner].Index], candidate)
		}
	}
	for index := range result {
		sort.Strings(result[index].DuplicateChains)
	}
	return result, nil
}

// candidateIdentity centralizes both representative selection and description ownership.
func candidateIdentity(candidate Candidate, policy RetentionPolicy) (selectionIdentity, bool) {
	key := selectionIdentity{group: candidate.GroupKey}
	switch policy {
	case RetentionExactChainDedup:
		key.path = chainfuncsflow.ExactKey(candidate.Chain)
	case RetentionFunctionFlowDedup:
		if flow, valid := chainfuncsflow.Project(candidate.Chain); valid {
			key.path = flow.Key(true)
		}
	default:
		return legacyIdentity(candidate, policy)
	}
	return key, key.path != ""
}

// legacyIdentity preserves the original four policies and their normalization contracts.
func legacyIdentity(candidate Candidate, policy RetentionPolicy) (selectionIdentity, bool) {
	nodes := NormalizeNodes(candidate.Nodes)
	key := selectionIdentity{group: candidate.GroupKey, path: PathID(nodes)}
	if len(nodes) == 0 {
		return key, false
	}
	switch policy {
	case RetentionSemanticDedup:
		if len(candidate.Relations) > 0 {
			key.path = semanticRelationID(nodes, candidate.Relations)
		}
	case RetentionHighestConfidence:
		key.group, key.path = bestGroup(candidate, nodes), endpointKey(nodes)
	case RetentionNodeEdgeDedup:
		key.path = StrictPathID(nodes, candidate.Edges)
	}
	return key, key.path != ""
}

// semanticRelationID rejects malformed relation alignment instead of guessing an identity.
func semanticRelationID(nodes []string, relations []Relation) string {
	if len(relations) != len(nodes)-1 {
		return ""
	}
	identities := make([]string, len(relations))
	for index, relation := range relations {
		if relation.Identity == "" {
			return ""
		}
		identities[index] = relation.Identity
	}
	return StrictPathID(nodes, identities)
}

// selectionOwner resolves coverage using the same proof as Retain, with no persistent mappings.
func selectionOwner(candidates []Candidate, candidate Candidate, policy RetentionPolicy, owners map[selectionIdentity]int, retained []int) (int, bool) {
	if policy != RetentionCoveredPathDedup {
		key, valid := candidateIdentity(candidate, policy)
		owner, found := owners[key]
		return owner, valid && found
	}
	short := prepareCoverage(candidate)
	for index, original := range retained {
		long := candidates[original]
		if covers(long, prepareCoverage(long), candidate, short) {
			return index, true
		}
	}
	return 0, false
}

// appendDescription deduplicates display strings and omits a repetition of the main chain.
func appendDescription(selection *Selection, main, duplicate Candidate) {
	description := chainfuncsflow.Description(duplicate.Chain)
	if description == "" || description == chainfuncsflow.Description(main.Chain) {
		return
	}
	for _, existing := range selection.DuplicateChains {
		if existing == description {
			return
		}
	}
	selection.DuplicateChains = append(selection.DuplicateChains, description)
}
