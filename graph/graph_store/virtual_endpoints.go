package graph_store

import (
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// NativeVirtualTarget verifies the attached facts of an endpoint without a node row.
func NativeVirtualTarget(id string, incoming []*basetypes.Edge) (basetypes.ToNode, error) {
	var target basetypes.ToNode
	for _, edge := range incoming {
		if edge == nil || edge.To != id || edge.UnresolvedTarget == nil {
			continue
		}
		if err := edge.ValidateUnresolvedTarget(); err != nil {
			return basetypes.ToNode{}, err
		}
		candidate := *edge.UnresolvedTarget
		if target.ID != "" && (!target.SameNodeIdentity(candidate) || target.WorkspaceID != candidate.WorkspaceID ||
			target.RepoPrefix != candidate.RepoPrefix || target.ProjectID != candidate.ProjectID) {
			return basetypes.ToNode{}, fmt.Errorf("%w: conflicting virtual target %q", ErrNativeNodeCollision, id)
		}
		target = candidate
	}
	return target, nil
}
