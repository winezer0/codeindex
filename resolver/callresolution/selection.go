package callresolution

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// FilterCallableNodes returns callable nodes accepted by an optional predicate.
func FilterCallableNodes(nodes []*basetypes.Node, accepts func(*basetypes.Node) bool) []*basetypes.Node {
	result := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil || !isCallableKind(node.Kind) || (accepts != nil && !accepts(node)) {
			continue
		}
		result = append(result, node)
	}
	return result
}

// FilterTargetKind preserves function-versus-method target semantics.
func FilterTargetKind(nodes []*basetypes.Node, targetKind basetypes.NodeKind) []*basetypes.Node {
	if targetKind != basetypes.KindFunction && targetKind != basetypes.KindMethod {
		return append([]*basetypes.Node(nil), nodes...)
	}
	return FilterCallableNodes(nodes, func(node *basetypes.Node) bool { return node.Kind == targetKind })
}

// FilterTypeNodes returns nodes eligible as type declarations.
func FilterTypeNodes(nodes []*basetypes.Node) []*basetypes.Node {
	result := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node != nil && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface) {
			result = append(result, node)
		}
	}
	return result
}

// SameMethodSetNamespace reports whether two declarations share a scoped package namespace.
func SameMethodSetNamespace(left, right *basetypes.Node) bool {
	if left == nil || right == nil {
		return false
	}
	if !sameOptionalIdentity(left.ScopeID, right.ScopeID) ||
		!sameOptionalIdentity(left.WorkspaceID, right.WorkspaceID) ||
		!sameOptionalIdentity(left.RepoPrefix, right.RepoPrefix) {
		return false
	}
	if left.PkgName != "" || right.PkgName != "" {
		return left.PkgName != "" && right.PkgName != "" && left.PkgName == right.PkgName
	}
	return path.Dir(normalizeSelectionPath(left.FilePath)) == path.Dir(normalizeSelectionPath(right.FilePath))
}

// isCallableKind identifies declaration kinds that can receive a call edge.
func isCallableKind(kind basetypes.NodeKind) bool {
	return kind == basetypes.KindFunction || kind == basetypes.KindMethod || kind == basetypes.KindClosure
}

// sameOptionalIdentity requires equal values whenever either side is scoped.
func sameOptionalIdentity(left, right string) bool {
	return left == "" && right == "" || left != "" && right != "" && left == right
}

// normalizeSelectionPath normalizes graph paths for namespace comparison.
func normalizeSelectionPath(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
}
