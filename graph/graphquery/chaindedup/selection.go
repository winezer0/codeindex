package chaindedup

import (
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
)

// candidateIdentity centralizes both representative selection and description ownership.
func candidateIdentity(candidate Candidate, policy selectionPolicy) (selectionIdentity, bool) {
	key := selectionIdentity{group: candidate.GroupKey}
	switch policy {
	case policyExact:
		key.path = exactChainKey(candidate)
	case policyFunctionFlow:
		if flow, valid := projectFunctionFlow(candidate); valid {
			key.path = flow.Key(!candidate.ignoreEndpointAPI)
		}
	default:
		return semanticIdentity(candidate)
	}
	return key, key.path != ""
}

// semanticIdentity compares normalized nodes and supplied relation identities.
func semanticIdentity(candidate Candidate) (selectionIdentity, bool) {
	nodes := NormalizeNodes(candidate.Nodes)
	key := selectionIdentity{group: candidate.GroupKey, path: PathID(nodes)}
	if len(nodes) == 0 {
		return key, false
	}
	if len(candidate.Relations) > 0 {
		key.path = semanticRelationID(nodes, candidate.Relations)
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
func selectionOwner(candidates []Candidate, candidate Candidate, policy selectionPolicy, owners map[selectionIdentity]int, retained []int) (int, bool) {
	if policy != policyCovered {
		key, valid := candidateIdentity(candidate, policy)
		owner, found := owners[key]
		return owner, valid && found
	}
	if candidate.DirectOperation {
		owner, found := owners[operationKey(candidate)]
		return owner, found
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

// chainIdentities caches only immutable chain projections within one invocation.
type chainIdentities struct {
	exactLoaded bool
	exact       string
	flowLoaded  bool
	flow        chainfuncsflow.Flow
	flowValid   bool
}

// exactChainKey reuses occurrence identity when a pipeline supplied a local cache.
func exactChainKey(candidate Candidate) string {
	if candidate.identities == nil {
		return chainfuncsflow.ExactKey(candidate.Chain)
	}
	cache := candidate.identities
	if !cache.exactLoaded {
		cache.exact = chainfuncsflow.ExactKey(candidate.Chain)
		cache.exactLoaded = true
	}
	return cache.exact
}

// projectFunctionFlow reuses a concrete function projection across ordered steps.
func projectFunctionFlow(candidate Candidate) (chainfuncsflow.Flow, bool) {
	if candidate.identities == nil {
		return chainfuncsflow.Project(candidate.Chain)
	}
	cache := candidate.identities
	if !cache.flowLoaded {
		cache.flow, cache.flowValid = chainfuncsflow.Project(candidate.Chain)
		cache.flowLoaded = true
	}
	return cache.flow, cache.flowValid
}
