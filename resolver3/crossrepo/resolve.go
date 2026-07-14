package crossrepo

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CrossRepoResolver resolves edges across repository boundaries.
type CrossRepoResolver struct {
	g graph_store.Store
}

// NewCrossRepoResolver creates a resolver for cross-repo edges.
func NewCrossRepoResolver(g graph_store.Store) *CrossRepoResolver {
	return &CrossRepoResolver{g: g}
}

// ResolveAll resolves cross-repo references by name matching inside the same workspace.
func (cr *CrossRepoResolver) ResolveAll() int {
	count := 0
	for _, e := range cr.g.AllEdges() {
		if e.Kind != basetypes.EdgeCalls && e.Kind != basetypes.EdgeImports {
			continue
		}
		if !isUnresolvedCrossRepo(e.To) {
			continue
		}
		target := extractCrossRepoName(e.To)
		if target == "" {
			continue
		}
		// Match by qualified name across repos in the same workspace
		wsID := callerWorkspace(cr.g, e.From)
		for _, n := range cr.g.AllNodes() {
			if n == nil {
				continue
			}
			if n.Name == target && sameWorkspace(cr.g, n.ID, wsID) {
				e.To = n.ID
				e.CrossRepo = true
				count++
				break
			}
		}
	}
	return count
}

func isUnresolvedCrossRepo(nodeID string) bool {
	return strings.HasPrefix(nodeID, "ext::") || strings.HasPrefix(nodeID, "cross::")
}

func extractCrossRepoName(nodeID string) string {
	if idx := strings.LastIndex(nodeID, "::"); idx >= 0 {
		return nodeID[idx+2:]
	}
	return ""
}

func callerWorkspace(g graph_store.Store, nodeID string) string {
	n := g.GetNode(nodeID)
	if n == nil {
		return ""
	}
	if n.WorkspaceID != "" {
		return n.WorkspaceID
	}
	return n.PkgName
}

func sameWorkspace(g graph_store.Store, nodeID, wsID string) bool {
	if wsID == "" {
		return true
	}
	n := g.GetNode(nodeID)
	if n == nil {
		return false
	}
	return n.WorkspaceID == wsID || (n.WorkspaceID == "" && n.PkgName == wsID)
}

// Ensure imports of strings is present.
var _ = strings.Index
