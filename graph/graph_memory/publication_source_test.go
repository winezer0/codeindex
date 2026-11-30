package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// publicationFixture creates atomic facts shared by snapshot lifecycle assertions.
func publicationFixture(t *testing.T) (*Graph, scope.CodeScope, []*basetypes.Node, *basetypes.Edge) {
	t.Helper()
	g := New()
	s := testImportScope("publication", "project")
	nodes := []*basetypes.Node{}
	for _, spec := range []struct {
		name string
		kind basetypes.NodeKind
	}{{"Caller", basetypes.KindFunction}, {"Target", basetypes.KindMethod}, {"Limit", basetypes.KindConstant}} {
		n := &basetypes.Node{Kind: spec.kind, Name: spec.name, FilePath: "main.go", Language: basetypes.LanguageGo, WorkspaceID: s.WorkspaceID, RepoPrefix: s.RepoPrefix, ProjectID: s.ProjectID, ScopeID: s.ScopeID, Meta: map[string]any{"test": "original"}}
		n.QualName = "demo." + spec.name
		n.InitNodeID()
		require.NoError(t, g.AddNodeContext(t.Context(), n))
		nodes = append(nodes, n)
	}
	target := basetypes.ToNodeFromID(nodes[1].ID)
	e := &basetypes.Edge{From: nodes[0].ID, To: target.ToNodeID(), Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, SourceFile: "main.go", Line: 2, SourceCol: 1, Meta: map[string]any{"test": "original"}, Vias: []string{"ast"}}
	require.NoError(t, g.AddEdgeContext(t.Context(), e))
	return g, s, nodes, e
}

// publicationConstant builds an exact sidecar row for the fixture's constant.
func publicationConstant(s scope.CodeScope, n *basetypes.Node) graph_store.ConstantValueRow {
	return graph_store.ConstantValueRow{WorkspaceID: s.WorkspaceID, RepoPrefix: s.RepoPrefix, ScopeID: s.ScopeID, NodeID: n.ID, FilePath: n.FilePath, Value: "42"}
}

// TestPublicationSourceIsolationAndRelease verifies detached records and complete storage release.
func TestPublicationSourceIsolationAndRelease(t *testing.T) {
	g, s, nodes, edge := publicationFixture(t)
	row := publicationConstant(s, nodes[2])
	require.NoError(t, g.ReplaceConstantValuesContext(t.Context(), s.ScopeID, "main.go", []graph_store.ConstantValueRow{row}))
	for n := range g.SnapshotNodes() {
		n.Name = "changed"
		n.Meta["test"] = "changed"
		break
	}
	for e := range g.SnapshotEdges() {
		e.To = "changed"
		e.Meta["test"] = "changed"
		e.Vias[0] = "changed"
		break
	}
	want := map[string]*basetypes.Node{}
	for _, n := range nodes {
		want[n.ID] = n
	}
	got := map[string]*basetypes.Node{}
	for n := range g.SnapshotNodes() {
		got[n.ID] = n
	}
	require.Equal(t, want, got)
	var edges []*basetypes.Edge
	for e := range g.SnapshotEdges() {
		edges = append(edges, e)
	}
	require.Equal(t, []*basetypes.Edge{edge}, edges)
	before, err := g.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	require.Equal(t, graph_store.SidecarSnapshot{ConstantValues: []graph_store.ConstantValueRow{row}}, before)
	g.ReleaseSnapshot()
	require.Empty(t, g.scopes)
	require.Empty(t, g.constValues)
	require.Empty(t, g.SnapshotImportBindings())
	require.Empty(t, g.allNodes())
	require.Empty(t, g.allEdges())
	require.Empty(t, g.findNodesByName(nodes[0].Name))
	require.Empty(t, g.getFileNodes("main.go"))
	after, err := g.SidecarSnapshotContext(t.Context())
	require.NoError(t, err)
	require.Empty(t, after.ConstantValues)
	registered, err := g.ListProjectScopesContext(t.Context())
	require.NoError(t, err)
	require.Empty(t, registered)
	g.ReleaseSnapshot()
}

// TestPublicationBindingCandidatesAreDetached checks nested slice ownership and repeatable order.
func TestPublicationBindingCandidatesAreDetached(t *testing.T) {
	g, s, nodes, _ := publicationFixture(t)
	rows := completeTestImportBindings([]graph_store.ImportBinding{{BindingKind: basetypes.ImportBindingKindNamed, Language: basetypes.LanguageGo, FilePath: "main.go", ImportPath: "example/lib", LocalName: "lib", ImportedName: "lib", StartLine: 1, CandidateUnitIDs: []string{nodes[0].ID}}})
	require.NoError(t, g.ReplaceImportBindingsInScopeContext(t.Context(), s, "main.go", rows))
	want := g.SnapshotImportBindings()
	got := g.SnapshotImportBindings()
	require.Equal(t, want, got)
	got[0].CandidateUnitIDs[0] = "changed"
	require.Equal(t, want, g.SnapshotImportBindings())
	g.ReleaseSnapshot()
	require.Empty(t, g.SnapshotImportBindings())
}

// TestSnapshotSidecarValidation keeps invalid and cancelled updates transactional.
func TestSnapshotSidecarValidation(t *testing.T) {
	g, s, nodes, _ := publicationFixture(t)
	ctx := t.Context()
	row := publicationConstant(s, nodes[2])
	snapshot := graph_store.SidecarSnapshot{ConstantValues: []graph_store.ConstantValueRow{row}}
	require.NoError(t, g.ApplySidecarSnapshotContext(ctx, snapshot))
	got, err := g.SidecarSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, snapshot, got)
	bad := row
	bad.ScopeID = "missing"
	require.Error(t, g.ApplySidecarSnapshotContext(ctx, graph_store.SidecarSnapshot{ConstantValues: []graph_store.ConstantValueRow{bad}}))
	bad = row
	bad.NodeID = "missing"
	require.Error(t, g.ApplySidecarSnapshotContext(ctx, graph_store.SidecarSnapshot{ConstantValues: []graph_store.ConstantValueRow{bad}}))
	require.Error(t, g.ReplaceConstantValuesContext(ctx, s.ScopeID, "other.go", []graph_store.ConstantValueRow{row}))
	require.Error(t, g.ReplaceConstantValuesContext(ctx, "missing", "main.go", nil))
	require.Error(t, g.ReplaceConstantValuesContext(ctx, s.ScopeID, "../outside.go", nil))
	require.Error(t, g.ReplaceConstantValuesContext(ctx, s.ScopeID, "main.go", []graph_store.ConstantValueRow{bad}))
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, g.ReplaceConstantValuesContext(cancelled, s.ScopeID, "main.go", nil), context.Canceled)
	require.ErrorIs(t, g.ApplySidecarSnapshotContext(cancelled, snapshot), context.Canceled)
	_, err = g.SidecarSnapshotContext(cancelled)
	require.ErrorIs(t, err, context.Canceled)
	got, err = g.SidecarSnapshotContext(ctx)
	require.NoError(t, err)
	require.Equal(t, snapshot, got)
	require.NoError(t, g.ReplaceConstantValuesContext(ctx, s.ScopeID, "main.go", nil))
	got, err = g.SidecarSnapshotContext(ctx)
	require.NoError(t, err)
	require.Empty(t, got.ConstantValues)
}
