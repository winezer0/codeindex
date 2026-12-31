package toolscontract

import (
	"errors"

	"github.com/winezer0/parser/basetypes"
)

const evidencePathDomain = "evidence-path"

var errInvalidEvidencePath = errors.New("graph path: nodes and edges are not contiguous")

// EvidencePathID preserves ordered nodes and complete edge evidence, including call sites and slots.
func EvidencePathID(path GraphPath) (string, error) {
	return EvidenceIdentityCache(nil).PathID(path)
}

// EvidenceIdentityCache reuses edge identities by pointer within one immutable query projection.
type EvidenceIdentityCache map[*EdgeInfo]string

// EdgeID returns the complete edge identity, retaining it when the cache is enabled.
func (c EvidenceIdentityCache) EdgeID(edge *EdgeInfo) (string, error) {
	if id, ok := c[edge]; ok {
		return id, nil
	}
	id, err := edge.EvidenceIdentity()
	if err == nil && c != nil {
		c[edge] = id
	}
	return id, err
}

// PathID derives the same canonical identity as EvidencePathID using cached edge identities.
func (c EvidenceIdentityCache) PathID(path GraphPath) (string, error) {
	identities, err := c.pathRelations(path)
	if err != nil {
		return "", err
	}
	return basetypes.NativeIdentityID(evidencePathDomain, path.NodeIDs, identities), nil
}

// SameEvidencePath compares full path identities without relying on short IDs.
func SameEvidencePath(left, right GraphPath) (bool, error) {
	leftEdges, err := evidencePathRelations(left)
	if err != nil {
		return false, err
	}
	rightEdges, err := evidencePathRelations(right)
	if err != nil {
		return false, err
	}
	return equalPathParts(left.NodeIDs, right.NodeIDs) && equalPathParts(leftEdges, rightEdges), nil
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
	return EvidenceIdentityCache(nil).pathRelations(path)
}

// pathRelations checks continuity and preserves identity for each edge occurrence.
func (c EvidenceIdentityCache) pathRelations(path GraphPath) ([]string, error) {
	if len(path.NodeIDs) == 0 || len(path.Edges) != len(path.NodeIDs)-1 {
		return nil, errInvalidEvidencePath
	}
	for _, id := range path.NodeIDs {
		if id == "" {
			return nil, errInvalidEvidencePath
		}
	}
	identities := make([]string, len(path.Edges))
	for index := range path.Edges {
		edge := &path.Edges[index]
		if edge.From != path.NodeIDs[index] || edge.To != path.NodeIDs[index+1] {
			return nil, errInvalidEvidencePath
		}
		identity, err := c.EdgeID(edge)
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
