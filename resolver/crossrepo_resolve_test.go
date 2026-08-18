package resolver

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestCrossRepoResolution_SameWorkspace verifies cross-repository symbol resolution within the same workspace.
func TestCrossRepoResolution_SameWorkspace(t *testing.T) {
	g := graph_memory.New()

	// Repo A: defines function Process
	nodeFuncA := &basetypes.Node{
		ID:       "repo_a/pkg.Process",
		Kind:     basetypes.KindFunction,
		Name:     "Process",
		FilePath: "repo_a/pkg/handler.go",
		PkgName:  "repo_a",
	}
	// Repo B: calls Process (cross-repo reference)
	nodeCaller := &basetypes.Node{
		ID:       "repo_b/pkg.Caller",
		Kind:     basetypes.KindFunction,
		Name:     "Caller",
		FilePath: "repo_b/pkg/main.go",
		PkgName:  "repo_b",
	}
	edge := &basetypes.Edge{
		From:       "repo_b/pkg.Caller",
		To:         "UNRS::Process",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "repo_b/pkg/main.go",
		Line:       10,
	}

	g.AddNodeContext(context.Background(), nodeFuncA)
	g.AddNodeContext(context.Background(), nodeCaller)
	g.AddEdgeContext(context.Background(), edge)

	r := New(g)
	r.SetWorkspaceMembership(func(repoPrefix string) string {
		return "myapp"
	})

	count := mustResolveAll(t, r)
	if count < 1 {
		t.Fatalf("expected at least 1 resolution, got %d", count)
	}

	resolved := findEdgeInGraph(g, "repo_b/pkg.Caller", "repo_a/pkg.Process", basetypes.EdgeCalls)
	if resolved == nil {
		t.Fatal("expected cross-repo resolution to repo_a/pkg.Process")
	}
	if resolved.Confidence < 0.5 || resolved.Confidence > 0.7 {
		t.Errorf("cross-repo confidence should be ~0.6, got %v", resolved.Confidence)
	}
}

// TestCrossRepoResolution_DifferentWorkspace verifies that cross-workspace references are not resolved.
func TestCrossRepoResolution_DifferentWorkspace(t *testing.T) {
	g := graph_memory.New()

	nodeFuncA := &basetypes.Node{
		ID:       "repo_a/pkg.Process",
		Kind:     basetypes.KindFunction,
		Name:     "Process",
		FilePath: "repo_a/pkg/handler.go",
		PkgName:  "repo_a",
	}
	nodeCaller := &basetypes.Node{
		ID:       "repo_b/pkg.Caller",
		Kind:     basetypes.KindFunction,
		Name:     "Caller",
		FilePath: "repo_b/pkg/main.go",
		PkgName:  "repo_b",
	}
	edge := &basetypes.Edge{
		From:       "repo_b/pkg.Caller",
		To:         "UNRS::Process",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "repo_b/pkg/main.go",
		Line:       10,
	}

	g.AddNodeContext(context.Background(), nodeFuncA)
	g.AddNodeContext(context.Background(), nodeCaller)
	g.AddEdgeContext(context.Background(), edge)

	r := New(g)
	r.SetWorkspaceMembership(func(repoPrefix string) string {
		if repoPrefix == "repo_a" {
			return "ws-a"
		}
		return "ws-b"
	})

	mustResolveAll(t, r)

	resolved := findEdgeInGraph(g, "repo_b/pkg.Caller", "repo_a/pkg.Process", basetypes.EdgeCalls)
	if resolved != nil {
		t.Error("cross-workspace resolution should NOT resolve to repo_a")
	}
}

// TestCrossRepoResolution_SameRepoPriority verifies that same-repository takes priority over cross-repository.
func TestCrossRepoResolution_SameRepoPriority(t *testing.T) {
	g := graph_memory.New()

	nodeFuncA := &basetypes.Node{
		ID:       "repo_a/pkg.Helper",
		Kind:     basetypes.KindFunction,
		Name:     "Helper",
		FilePath: "repo_a/pkg/a.go",
		PkgName:  "repo_a",
	}
	nodeFuncB := &basetypes.Node{
		ID:       "repo_b/pkg.Helper",
		Kind:     basetypes.KindFunction,
		Name:     "Helper",
		FilePath: "repo_b/pkg/c.go",
		PkgName:  "repo_b",
	}
	nodeCaller := &basetypes.Node{
		ID:       "repo_b/pkg/Caller",
		Kind:     basetypes.KindFunction,
		Name:     "Caller",
		FilePath: "repo_b/pkg/main.go",
		PkgName:  "repo_b",
	}
	edge := &basetypes.Edge{
		From:       "repo_b/pkg/Caller",
		To:         "UNRS::Helper",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "repo_b/pkg/main.go",
		Line:       5,
	}

	g.AddNodeContext(context.Background(), nodeFuncA)
	g.AddNodeContext(context.Background(), nodeFuncB)
	g.AddNodeContext(context.Background(), nodeCaller)
	g.AddEdgeContext(context.Background(), edge)

	r := New(g)
	r.SetWorkspaceMembership(func(repoPrefix string) string {
		return "myapp"
	})

	mustResolveAll(t, r)

	resolved := findEdgeInGraph(g, "repo_b/pkg/Caller", "repo_b/pkg.Helper", basetypes.EdgeCalls)
	if resolved == nil {
		t.Fatal("same-repo resolution should take priority")
	}
	if resolved.Confidence < 0.9 {
		t.Errorf("same-repo confidence should be >= 0.9, got %v", resolved.Confidence)
	}
}

// TestCrossRepoResolution_NoWorkspaceCallback verifies that without a callback, it falls back to global matching.
func TestCrossRepoResolution_NoWorkspaceCallback(t *testing.T) {
	g := graph_memory.New()

	nodeFuncA := &basetypes.Node{
		ID:       "repo_a/pkg.Process",
		Kind:     basetypes.KindFunction,
		Name:     "Process",
		FilePath: "repo_a/pkg/handler.go",
		PkgName:  "repo_a",
	}
	nodeCaller := &basetypes.Node{
		ID:       "repo_b/pkg.Caller",
		Kind:     basetypes.KindFunction,
		Name:     "Caller",
		FilePath: "repo_b/pkg/main.go",
		PkgName:  "repo_b",
	}
	edge := &basetypes.Edge{
		From:       "repo_b/pkg.Caller",
		To:         "UNRS::Process",
		Kind:       basetypes.EdgeCalls,
		SourceFile: "repo_b/pkg/main.go",
		Line:       10,
	}

	g.AddNodeContext(context.Background(), nodeFuncA)
	g.AddNodeContext(context.Background(), nodeCaller)
	g.AddEdgeContext(context.Background(), edge)

	r := New(g)
	// Do not set workspace membership
	mustResolveAll(t, r)

	resolved := findEdgeInGraph(g, "repo_b/pkg.Caller", "repo_a/pkg.Process", basetypes.EdgeCalls)
	if resolved == nil {
		t.Fatal("without workspace callback, should fall back to global match")
	}
	if resolved.Confidence > 0.6 {
		t.Errorf("global fallback confidence should be �?.5, got %v", resolved.Confidence)
	}
}

// findEdgeInGraph searches for an edge matching from+to+kind in the graph.
func findEdgeInGraph(g *graph_memory.Graph, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, e := range graph_testutil.OutEdgesNoT(context.Background(), g, from) {
		if e != nil && e.To == to && e.Kind == kind {
			return e
		}
	}
	return nil
}
