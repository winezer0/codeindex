package toolscontract

import (
	"errors"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
)

var errInvalidEvidencePath = errors.New("graph path: nodes and edges are not contiguous")

// EvidencePathID preserves ordered nodes and complete edge evidence, including call sites and slots.
func EvidencePathID(path GraphPath) (string, error) {
	identities, err := evidencePathRelations(path)
	if err != nil {
		return "", err
	}
	return chaindedup.StrictPathID(path.NodeIDs, identities), nil
}

// ContainsEvidencePath proves contiguous containment without discarding call positions or slots.
func ContainsEvidencePath(container, part GraphPath) bool {
	left, err := evidencePathRelations(container)
	if err != nil {
		return false
	}
	right, err := evidencePathRelations(part)
	if err != nil || len(part.NodeIDs) > len(container.NodeIDs) {
		return false
	}
	for start := 0; start+len(part.NodeIDs) <= len(container.NodeIDs); start++ {
		if equalPathParts(container.NodeIDs[start:start+len(part.NodeIDs)], part.NodeIDs) &&
			equalPathParts(left[start:start+len(right)], right) {
			return true
		}
	}
	return false
}

// evidencePathRelations validates continuity before delegating edge identity to the canonical contract.
func evidencePathRelations(path GraphPath) ([]string, error) {
	if len(path.NodeIDs) == 0 || len(path.Edges) != len(path.NodeIDs)-1 {
		return nil, errInvalidEvidencePath
	}
	identities := make([]string, len(path.Edges))
	for index, edge := range path.Edges {
		if edge.From != path.NodeIDs[index] || edge.To != path.NodeIDs[index+1] {
			return nil, errInvalidEvidencePath
		}
		identity, err := edge.EvidenceIdentity()
		if err != nil {
			return nil, err
		}
		identities[index] = identity
	}
	return identities, nil
}

// equalPathParts compares ordered identity components without normalizing symbols.
func equalPathParts(left, right []string) bool {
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
