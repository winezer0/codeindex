package chainfuncsflow

// ProjectionFailure identifies the first reason that prevents a proven projection.
// An empty value means success; it does not establish audit coverage.
type ProjectionFailure string

const (
	FailureChainInvalid      ProjectionFailure = "chain_invalid"
	FailureNodeIdentity      ProjectionFailure = "node_identity_missing"
	FailureEdgeEvidence      ProjectionFailure = "edge_evidence_missing"
	FailureOwnerMissing      ProjectionFailure = "owner_missing"
	FailurePositionMissing   ProjectionFailure = "definition_position_missing"
	FailureTransitionUnknown ProjectionFailure = "transition_unknown"
	FailureNodeMissing       ProjectionFailure = "node_missing"
	FailureTruncated         ProjectionFailure = "path_truncated"
)

// ProjectionFailure explains the same decision used by Project without guessing facts.
func (chain Chain) ProjectionFailure() ProjectionFailure {
	_, reason := project(chain)
	return reason
}

// chainFailure validates the exact shape and identities required for projection.
func chainFailure(chain Chain, projection bool) ProjectionFailure {
	if len(chain.Nodes) == 0 || len(chain.Edges) != len(chain.Nodes)-1 {
		return FailureChainInvalid
	}
	for _, node := range chain.Nodes {
		if node.ID == "" {
			return FailureNodeIdentity
		}
	}
	for _, edge := range chain.Edges {
		if edge.Identity == "" && (!projection || edge.ProjectionIdentity == "") {
			return FailureEdgeEvidence
		}
	}
	return ""
}
