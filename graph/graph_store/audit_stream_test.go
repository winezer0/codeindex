package graph_store

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type auditFixtureStream struct {
	ContextGraphReader
	nodes []*basetypes.Node
	edges []*basetypes.Edge
}

// StreamAuditSnapshotContext emits the fixture in the required node-before-edge order.
func (s auditFixtureStream) StreamAuditSnapshotContext(_ context.Context, node func(*basetypes.Node) error, edge func(*basetypes.Edge) error) error {
	for _, value := range s.nodes {
		if err := node(value); err != nil {
			return err
		}
	}
	for _, value := range s.edges {
		if err := edge(value); err != nil {
			return err
		}
	}
	return nil
}

// TestStreamAuditPreservesOwnershipRules compares the shared snapshot validator with streaming validation.
func TestStreamAuditPreservesOwnershipRules(t *testing.T) {
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	require.NoError(t, err)
	makeNode := func(kind basetypes.NodeKind, name string, line int) *basetypes.Node {
		node := &basetypes.Node{Kind: kind, Name: name, FilePath: "main.go", StartLine: line, StartCol: 1, Language: basetypes.LanguageGo, ScopeID: scopeID}
		node.InitNodeID()
		return node
	}
	first, second, param := makeNode(basetypes.KindFunction, "first", 1), makeNode(basetypes.KindFunction, "second", 4), makeNode(basetypes.KindParam, "value", 2)
	nodes := []*basetypes.Node{first, second, param}
	owners := []*basetypes.Edge{{From: param.ID, To: first.ID, Kind: basetypes.EdgeParamOf}, {From: param.ID, To: second.ID, Kind: basetypes.EdgeParamOf}}
	for _, edges := range [][]*basetypes.Edge{nil, owners[:1], owners, {{From: "missing", To: first.ID, Kind: basetypes.EdgeCalls}}} {
		want := ValidateFinalGraphSnapshot(nodes, edges)
		got := AuditGraphContext(t.Context(), auditFixtureStream{nodes: nodes, edges: edges})
		if want == nil {
			require.NoError(t, got)
		} else {
			require.ErrorContains(t, got, want.Error())
		}
		for _, category := range []error{ErrInvalidBindingOwnership, ErrPersistedEdgeEndpoint} {
			require.Equal(t, errors.Is(want, category), errors.Is(got, category))
		}
	}
}

// TestStreamAuditRejectsVirtualSource keeps batch and streaming admission identical.
func TestStreamAuditRejectsVirtualSource(t *testing.T) {
	caller := scopedEndpointNode("Caller", "scope-a", 1)
	target := scopedEndpointNode("Target", "scope-a", 2)
	virtual := caller.IdentityTarget()
	virtual.IsResolved = false
	for _, kind := range []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeReturnsTo, basetypes.EdgeValueFlow} {
		t.Run(string(kind), func(t *testing.T) {
			edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: kind, UnresolvedSource: virtual.Clone()}
			nodes, edges := []*basetypes.Node{caller, target}, []*basetypes.Edge{edge}
			require.ErrorIs(t, ValidateFinalGraphSnapshot(nodes, edges), ErrPersistedEdgeEndpoint)
			require.ErrorIs(t, AuditGraphContext(t.Context(), auditFixtureStream{nodes: nodes, edges: edges}), ErrPersistedEdgeEndpoint)
			edge.UnresolvedSource = nil
			require.NoError(t, ValidateFinalGraphSnapshot(nodes, edges))
			require.NoError(t, AuditGraphContext(t.Context(), auditFixtureStream{nodes: nodes, edges: edges}))
		})
	}
}

// TestFinalPersistedEndpointAcceptsNativeKeys validates shape without guessing resolution state.
func TestFinalPersistedEndpointAcceptsNativeKeys(t *testing.T) {
	native := scopedEndpointNode("Caller", "scope-a", 1).ID
	for _, unresolved := range []bool{false, true} {
		require.True(t, IsFinalPersistedEndpoint(native, unresolved))
		require.False(t, IsFinalPersistedEndpoint("not-native", unresolved))
	}
}
