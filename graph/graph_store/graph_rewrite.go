package graph_store

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// ErrGraphRevisionConflict requires rebuilding a rewrite from a fresh graph snapshot.
var ErrGraphRevisionConflict = errors.New("graph rewrite revision conflict")

// ErrGraphRewriteUnavailable identifies a backend that cannot publish a complete graph rewrite.
var ErrGraphRewriteUnavailable = errors.New("atomic graph rewrite capability is unavailable")

// GraphRewrite replaces derived nodes and edges and removes obsolete nodes atomically.
// ExpectedRevision must describe every input used to prepare this rewrite.
type GraphRewrite struct {
	ExpectedRevision uint64
	Nodes            []*basetypes.Node
	Edges            basetypes.EdgeMutation
	RemoveNodeIDs    []string
}

// ContextGraphRewriter commits a rewrite once, or leaves graph and revision unchanged.
type ContextGraphRewriter interface {
	ApplyGraphRewriteContext(context.Context, GraphRewrite) error
}

const invalidGraphRewriteNode = "graph rewrite requires an existing node with unchanged scope identity: %q"

// ValidateGraphRewriteNodes limits rewrites to existing nodes in their original ownership boundary.
func ValidateGraphRewriteNodes(nodes []*basetypes.Node, existing map[string]*basetypes.Node) error {
	seen := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		if node == nil {
			return fmt.Errorf(invalidGraphRewriteNode, "")
		}
		old := existing[node.ID]
		if node.ID == "" || seen[node.ID] || old == nil || old.ScopeID != node.ScopeID || old.WorkspaceID != node.WorkspaceID || old.RepoPrefix != node.RepoPrefix || old.ProjectID != node.ProjectID {
			return fmt.Errorf(invalidGraphRewriteNode, node.ID)
		}
		seen[node.ID] = true
	}
	return nil
}
