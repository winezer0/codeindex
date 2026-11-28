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
