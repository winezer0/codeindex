package resolver

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestCrossRepoResolution_SameWorkspace verifies same-workspace candidates remain non-authoritative.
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
		To:         unresolvedTestID("Process"),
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

	resolved := findUnresolvedEdgeInGraph(g, "repo_b/pkg.Caller")
	if resolved == nil || basetypes.IsResolvedTarget(resolved.To) {
		t.Fatal("expected unresolved same-workspace candidate")
	}
	if resolved.Meta[basetypes.MetaCandidateEvidence] == nil {
		t.Fatal("same-workspace candidate evidence missing")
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
		To:         unresolvedTestID("Process"),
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

// TestCrossRepoResolution_SameRepoPriority verifies that same-repository evidence is not authoritative alone.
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
		To:         unresolvedTestID("Helper"),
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

	resolved := findUnresolvedEdgeInGraph(g, "repo_b/pkg/Caller")
	if resolved == nil || basetypes.IsResolvedTarget(resolved.To) {
		t.Fatal("same-repo candidate must remain unresolved")
	}
	if resolved.Meta[basetypes.MetaCandidateEvidence] == nil {
		t.Fatal("same-repo candidate evidence missing")
	}
}

// TestCrossRepoResolution_NoWorkspaceCallback verifies that global matching remains non-authoritative.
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
		To:         unresolvedTestID("Process"),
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

	resolved := findUnresolvedEdgeInGraph(g, "repo_b/pkg.Caller")
	if resolved == nil || basetypes.IsResolvedTarget(resolved.To) {
		t.Fatal("without workspace callback, global match must remain unresolved")
	}
	if basetypes.OriginScore(resolved.Origin, resolved.Kind) > 0.6 {
		t.Errorf("global fallback score should be <= 0.6, got %v", basetypes.OriginScore(resolved.Origin, resolved.Kind))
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

func findUnresolvedEdgeInGraph(g *graph_memory.Graph, from string) *basetypes.Edge {
	for _, e := range graph_testutil.OutEdgesNoT(context.Background(), g, from) {
		if e != nil && e.Kind == basetypes.EdgeCalls {
			return e
		}
	}
	return nil
}
