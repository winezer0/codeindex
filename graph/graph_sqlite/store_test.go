package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/storetest"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestSQLiteStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) storetest.ConformanceStore {
		dir := t.TempDir()
		s, err := graph_sqlite.Open(filepath.Join(dir, "test.sqlite"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

// TestNodeResolutionClassificationRoundTrip verifies that structured classification persists independently of Meta.
func TestNodeResolutionClassificationRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := graph_sqlite.Open(filepath.Join(dir, "source.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "external", Kind: basetypes.KindFunction, Name: "external", ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, DeclarationOrigin: basetypes.DeclarationSynthetic, CallBoundaryKind: basetypes.CallBoundaryNative, Meta: map[string]any{"classification_note": "preserved"}})
	got := graph_testutil.Node(t, context.Background(), s, "external")
	if got == nil || got.ModuleClass != basetypes.ModuleDependency || got.ResolutionState != basetypes.ResolutionExternal || got.DeclarationOrigin != basetypes.DeclarationSynthetic || got.CallBoundaryKind != basetypes.CallBoundaryNative {
		t.Fatalf("node classification = %#v", got)
	}
	if got.Meta["classification_note"] != "preserved" {
		t.Fatalf("metadata = %#v", got.Meta)
	}
}
func TestNodeVersionRoundTripFromCanonicalIdentity(t *testing.T) {
	dir := t.TempDir()
	s, err := graph_sqlite.Open(filepath.Join(dir, "version.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	node := &basetypes.Node{
		Kind: basetypes.KindModule, Name: "example.com/library", PkgName: "example.com/library",
		Language: basetypes.LanguageGo, Version: "v1.2.3",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".",
	}
	node.ScopeID, err = scope.BuildScopeID(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	node.ID = (basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, PkgName: node.PkgName, Language: node.Language, Version: node.Version, ScopeID: node.ScopeID, IsResolved: true}).ToNodeID()
	if err := s.AddNodeContext(context.Background(), node); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.Node(t, context.Background(), s, node.ID)
	if got == nil {
		t.Fatal("Node round-trip returned nil")
	}
	if got.Version != node.Version {
		t.Fatalf("Node.Version = %q, want %q; node=%#v", got.Version, node.Version, got)
	}
	if err := graph_store.ValidatePersistedNode(got); err != nil {
		t.Fatalf("persisted node validation: %v", err)
	}
}

// TestSQLiteStoreNormalizesSyntheticLocationsAtWriteBoundary verifies invalid source locations are not persisted.
func TestSQLiteStoreNormalizesSyntheticLocationsAtWriteBoundary(t *testing.T) {
	dir := t.TempDir()
	s, err := graph_sqlite.Open(filepath.Join(dir, "location.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "external", Kind: basetypes.KindFunction, Name: "Run", ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, FilePath: "."})
	s.AddNodeContext(context.Background(), &basetypes.Node{ID: "invalid-range", Kind: basetypes.KindFunction, Name: "Range", FilePath: "handler.go", StartLine: 8, EndLine: 3})
	s.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: "external", Kind: basetypes.EdgeCalls, SourceFile: `./UNRS::target`, Line: 7})
	s.AddEdgeContext(context.Background(), &basetypes.Edge{From: "caller", To: "invalid-range", Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: -1})
	node := graph_testutil.Node(t, context.Background(), s, "external")
	if node == nil || node.FilePath != "" || node.StartLine != 0 {
		t.Fatalf("normalized external node = %#v", node)
	}
	rangeNode := graph_testutil.Node(t, context.Background(), s, "invalid-range")
	if rangeNode == nil || rangeNode.EndLine != 0 || rangeNode.EndCol != 0 {
		t.Fatalf("normalized invalid range = %#v", rangeNode)
	}
	edges := graph_testutil.OutEdges(t, context.Background(), s, "caller")
	if len(edges) != 2 {
		t.Fatalf("normalized edges = %#v", edges)
	}
	for _, edge := range edges {
		if edge.SourceFile == `./UNRS::target` || edge.Line < 0 {
			t.Fatalf("invalid edge location = %#v", edge)
		}
	}
}

// TestShadowBatchWriterCommitsMultipleBatchesTogether verifies one transaction spans batches.
func TestShadowBatchWriterCommitsMultipleBatchesTogether(t *testing.T) {
	dir := t.TempDir()
	s, err := graph_sqlite.Open(filepath.Join(dir, "shadow.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	nodes := []*basetypes.Node{
		{ID: "shadow-file", Kind: basetypes.KindFile, Name: "shadow.go", FilePath: "shadow.go"},
		{ID: "shadow-fn", Kind: basetypes.KindFunction, Name: "run", FilePath: "shadow.go"},
	}
	edges := []*basetypes.Edge{{From: "shadow-fn", To: "shadow-file", Kind: basetypes.EdgeMemberOf, SourceFile: "shadow.go", Line: 1}}
	s.BeginShadowLoadContext(context.Background())
	if err := s.AddShadowBatchContext(context.Background(), nodes[:1], nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddShadowBatchContext(context.Background(), nodes[1:], edges); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishShadowLoadContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := graph_testutil.NodeCount(t, context.Background(), s); got != 2 {
		t.Fatalf("node count = %d, want 2", got)
	}
	if got := graph_testutil.EdgeCount(t, context.Background(), s); got != 1 {
		t.Fatalf("edge count = %d, want 1", got)
	}
}
