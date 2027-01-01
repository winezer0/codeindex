package graph_store_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type failedScopeReader struct {
	graph_store.ScopeRegistry
	err error
}

// GetScopeContext returns a storage failure without fabricating a fallback scope.
func (reader failedScopeReader) GetScopeContext(_ context.Context, _ string) (scope.CodeScope, bool, error) {
	return scope.CodeScope{}, false, reader.err
}

// TestNativeScopePreparationPreservesOwnership checks scope lookup, fallback and exact ownership rejection.
func TestNativeScopePreparationPreservesOwnership(t *testing.T) {
	owner := nativeScopedNode(t, "owner")
	registry := graph_memory.New()
	require.NoError(t, registry.RegisterScopeContext(t.Context(), scope.CodeScope{
		ScopeID: owner.ScopeID, WorkspaceID: owner.WorkspaceID, RepoPrefix: owner.RepoPrefix, ProjectID: owner.ProjectID,
	}))
	for _, test := range []struct {
		name     string
		registry graph_store.ScopeRegistry
		node     *basetypes.Node
		fallback *basetypes.Node
		want     string
	}{
		{name: "nil node", registry: registry},
		{name: "unscoped input", node: &basetypes.Node{Name: "Run"}},
		{name: "registered", registry: registry, node: &basetypes.Node{Name: "Run", ScopeID: owner.ScopeID}},
		{name: "fallback", node: &basetypes.Node{Name: "Run"}, fallback: owner},
		{name: "registry missing", node: &basetypes.Node{ScopeID: owner.ScopeID}, want: fmt.Sprintf("scope registry is required for scope %q", owner.ScopeID)},
		{name: "unregistered", registry: registry, node: &basetypes.Node{ScopeID: "unknown"}, want: "scope \"unknown\" is not registered"},
		{name: "workspace conflict", registry: registry, node: &basetypes.Node{ScopeID: owner.ScopeID, WorkspaceID: "foreign"}, want: "node scope workspace \"foreign\" conflicts with \"audit\""},
		{name: "repo conflict", registry: registry, node: &basetypes.Node{ScopeID: owner.ScopeID, RepoPrefix: "foreign"}, want: "node scope repo prefix \"foreign\" conflicts with \"repo\""},
		{name: "project conflict", registry: registry, node: &basetypes.Node{ScopeID: owner.ScopeID, ProjectID: "foreign"}, want: "node scope project \"foreign\" conflicts with \".\""},
		{name: "fallback conflict", node: &basetypes.Node{ScopeID: owner.ScopeID, WorkspaceID: "foreign"}, fallback: owner, want: "node scope workspace \"foreign\" conflicts with \"audit\""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := graph_store.PopulateNodeScopeContext(t.Context(), test.registry, test.node, test.fallback)
			if test.want != "" {
				require.EqualError(t, err, test.want)
				return
			}
			require.NoError(t, err)
			if test.node != nil && (test.registry != nil || test.fallback != nil) {
				require.Equal(t, owner.ScopeID, test.node.ScopeID)
				require.Equal(t, owner.WorkspaceID, test.node.WorkspaceID)
				require.Equal(t, owner.RepoPrefix, test.node.RepoPrefix)
				require.Equal(t, owner.ProjectID, test.node.ProjectID)
				test.node.InitNodeID()
				require.NoError(t, graph_store.ValidatePersistedNode(test.node))
			}
		})
	}
	storageErr := errors.New("scope storage unavailable")
	err := graph_store.PopulateNodeScopeContext(t.Context(), failedScopeReader{err: storageErr}, &basetypes.Node{ScopeID: owner.ScopeID}, owner)
	require.ErrorIs(t, err, storageErr)
}

// TestNativeVirtualIdentityPreservesFacts rejects malformed facts and ownership collisions.
func TestNativeVirtualIdentityPreservesFacts(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", ScopeID: "scope", WorkspaceID: "first"}
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls}
	edge.SetTarget(target)
	valid, err := graph_store.NativeVirtualTarget(edge.To, []*basetypes.Edge{nil, {To: "other"}, edge, edge})
	require.NoError(t, err)
	require.Equal(t, *edge.UnresolvedTarget, valid)
	invalid := graph_store.CloneEdge(edge)
	invalid.UnresolvedTarget.Name = "Changed"
	_, err = graph_store.NativeVirtualTarget(edge.To, []*basetypes.Edge{invalid})
	require.EqualError(t, err, invalid.ValidateUnresolvedTarget().Error())
	foreign := graph_store.CloneEdge(edge)
	foreign.UnresolvedTarget.WorkspaceID = "second"
	require.NoError(t, foreign.ValidateUnresolvedTarget())
	_, err = graph_store.NativeVirtualTarget(edge.To, []*basetypes.Edge{edge, foreign})
	require.ErrorIs(t, err, graph_store.ErrNativeNodeCollision)
}

// TestNativeRewriteOwnershipRejectsCrossScope preserves identity ownership during atomic rewrites.
func TestNativeRewriteOwnershipRejectsCrossScope(t *testing.T) {
	owner := nativeScopedNode(t, "Run")
	foreign := *owner
	foreign.WorkspaceID = "foreign"
	for _, test := range []struct {
		name  string
		nodes []*basetypes.Node
		want  bool
	}{
		{"accepted", []*basetypes.Node{owner}, false},
		{"nil", []*basetypes.Node{nil}, true},
		{"missing", []*basetypes.Node{nativeScopedNode(t, "Missing")}, true},
		{"duplicate", []*basetypes.Node{owner, owner}, true},
		{"foreign", []*basetypes.Node{&foreign}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := graph_store.ValidateGraphRewriteNodes(test.nodes, map[string]*basetypes.Node{owner.ID: owner})
			require.Equal(t, test.want, err != nil)
		})
	}
}
