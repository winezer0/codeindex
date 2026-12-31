package graph_store

import (
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// IsScopedNativeNode identifies a compact persisted identity in a scoped graph.
// Unscoped graphs may still use arbitrary caller-owned identifiers.
func IsScopedNativeNode(node *basetypes.Node) bool {
	if node == nil || node.ScopeID == "" {
		return false
	}
	_, err := basetypes.ParseNativeID(node.ID)
	return err == nil
}

// CheckNativeNodeReplacement prevents an incoming node from claiming an existing native ID.
func CheckNativeNodeReplacement(existing, incoming *basetypes.Node) error {
	if existing == nil || !IsScopedNativeNode(incoming) {
		return nil
	}
	if !existing.IdentityTarget().SameNodeIdentity(incoming.IdentityTarget()) {
		return fmt.Errorf("%w: %q", ErrNativeNodeCollision, incoming.ID)
	}
	return nil
}
