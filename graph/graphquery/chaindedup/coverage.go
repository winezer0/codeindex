package chaindedup

import (
	"github.com/winezer0/parser/basetypes"
)

// Relation retains semantic identity and provenance independently of call locations.
type Relation struct {
	Identity string
	Origin   string
	State    string
}

// coveragePath caches normalized input and rejects ambiguous relation alignment.
type coveragePath struct {
	nodes     []string
	relations []Relation
	valid     bool
}

// retainCoverage preserves incomparable evidence while removing fully covered paths.
func retainCoverage(candidates []Candidate) []int {
	paths := make([]coveragePath, len(candidates))
	for index, candidate := range candidates {
		paths[index] = prepareCoverage(candidate)
	}
	result := make([]int, 0, len(candidates))
	for index := range candidates {
		if !coveredByAnother(candidates, paths, index) {
			result = append(result, index)
		}
	}
	return result
}

// prepareCoverage preserves malformed sequences rather than guessing missing edges.
func prepareCoverage(candidate Candidate) coveragePath {
	if candidate.DirectOperation {
		return coveragePath{}
	}
	path := coveragePath{nodes: NormalizeNodes(candidate.Nodes), relations: candidate.Relations}
	if len(path.relations) == 0 && len(candidate.Edges) > 0 {
		path.relations = make([]Relation, len(candidate.Edges))
		for index, kind := range candidate.Edges {
			path.relations[index].Identity = kind
		}
	}
	path.valid = len(path.nodes) > 0 && len(path.nodes) == len(candidate.Nodes)
	if len(path.relations) > 0 {
		path.valid = path.valid && len(path.nodes) == len(candidate.Nodes) && len(path.relations) == len(path.nodes)-1
	}
	for _, relation := range path.relations {
		if relation.Identity == "" {
			path.valid = false
		}
	}
	return path
}

// coveredByAnother uses a stable tie break only when coverage holds in both directions.
func coveredByAnother(candidates []Candidate, paths []coveragePath, current int) bool {
	for other := range candidates {
		if current == other || !covers(candidates[other], paths[other], candidates[current], paths[current]) {
			continue
		}
		if !covers(candidates[current], paths[current], candidates[other], paths[other]) ||
			candidateOrder(candidates[other], other, candidates[current], current) {
			return true
		}
	}
	return false
}

// covers requires compatible groups, evidence strength and contiguous relation semantics.
func covers(long Candidate, lp coveragePath, short Candidate, sp coveragePath) bool {
	if long.entryBinding != "" && (short.blockAPICoverage || (short.entryBinding != "" && short.entryBinding != long.entryBinding)) {
		return false
	}
	if !lp.valid || !sp.valid || long.GroupKey != short.GroupKey || len(lp.nodes) < len(sp.nodes) {
		return false
	}
	if long.Priority > short.Priority || !coverageStateAllows(long.State, short.State) ||
		compareConfidence(long.Confidence, short.Confidence) < 0 {
		return false
	}
	if (len(lp.relations) == 0) != (len(sp.relations) == 0) {
		return false
	}
	for start := 0; start+len(sp.nodes) <= len(lp.nodes); start++ {
		if coverageSegment(lp, sp, start) {
			return true
		}
	}
	return false
}

// coverageSegment compares the common segment, including each relation's weakest evidence.
func coverageSegment(long, short coveragePath, start int) bool {
	for index, node := range short.nodes {
		if node != long.nodes[start+index] {
			return false
		}
	}
	for index, relation := range short.relations {
		other := long.relations[start+index]
		if relation.Identity != other.Identity || !coverageStateAllows(other.State, relation.State) ||
			basetypes.OriginScore(other.Origin) < basetypes.OriginScore(relation.Origin) {
			return false
		}
		// Unknown origins are not interchangeable sources of evidence.
		if basetypes.OriginScore(relation.Origin) == 0 && relation.Origin != other.Origin {
			return false
		}
	}
	return true
}

// coverageStateAllows prevents unknown states from silently replacing known evidence.
func coverageStateAllows(covering, covered string) bool {
	return covering == covered || (stateRank(covering) > 0 && stateRank(covered) > 0 && stateRank(covering) >= stateRank(covered))
}

// operationKey binds a parser-confirmed occurrence to the caller's compatibility boundary.
func operationKey(candidate Candidate) selectionIdentity {
	return selectionIdentity{group: candidate.GroupKey, path: candidate.OperationID}
}

// directHit rejects contradictory operation markers on records carrying path evidence.
func directHit(c Candidate) bool {
	return c.DirectOperation && c.OperationID != "" && c.GroupKey != "" &&
		len(c.Chain.Edges) == 0 && len(c.Edges) == 0 && len(c.Relations) == 0 &&
		len(c.Nodes) <= 1 && len(c.Chain.Nodes) <= 1
}

// coverDirectOperations resolves syntax hits only after ordinary subpaths have been covered.
// A second surviving owner makes the operation ambiguous regardless of ranking.
func coverDirectOperations(candidates []Candidate, retained []int, owners map[selectionIdentity]int) []int {
	type match struct {
		index     int
		ambiguous bool
	}
	matches := make(map[selectionIdentity]match)
	for _, original := range retained {
		c := candidates[original]
		if !directHit(c) {
			continue
		}
		matches[operationKey(c)] = match{index: -1}
	}
	if len(matches) == 0 {
		return retained
	}
	for _, original := range retained {
		c := candidates[original]
		key := operationKey(c)
		previous, wanted := matches[key]
		if !wanted || previous.ambiguous || c.DirectOperation || len(c.Chain.Edges) == 0 {
			continue
		}
		if previous.index >= 0 || exactChainKey(c) == "" {
			matches[key] = match{ambiguous: true}
			continue
		}
		matches[key] = match{index: original}
	}
	result := retained[:0]
	for _, original := range retained {
		c := candidates[original]
		key := operationKey(c)
		if owner, ok := matches[key]; ok && !owner.ambiguous && owner.index >= 0 {
			if directHit(c) {
				continue
			}
			if owners != nil && owner.index == original {
				owners[key] = len(result)
			}
		}
		result = append(result, original)
	}
	return result
}
