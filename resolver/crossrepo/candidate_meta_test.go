package crossrepo

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestCrossRepoCallAmbiguousFallbackRecordsCandidates verifies that cross-repo fallback records candidate metadata.
func TestCrossRepoCallAmbiguousFallbackRecordsCandidates(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo_a", WorkspaceID: "myapp"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_c/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo_c", WorkspaceID: "myapp"})
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", PkgName: "repo_b", WorkspaceID: "myapp"})
	edge := &basetypes.Edge{From: "repo_b/pkg.Caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls}
	g.AddEdgeContext(context.Background(), edge)
	cr := mustNewCrossRepoResolver(t, g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string { return "myapp" })
	mustResolveAll(t, cr)
	assert.True(t, basetypes.IsUnresolvedTarget(edge.To))
	assert.Equal(t, 2, edge.Meta[basetypes.MetaCandidateCount])
	assert.Equal(t, []string{"repo_a/pkg.Process", "repo_c/pkg.Process"}, candidateIDs(t, edge))
	assert.Equal(t, basetypes.ResolverReasonAmbiguousFallback, edge.Meta[basetypes.MetaResolverReason])
}
func TestCrossRepoCallFiltersCandidatesByArity(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	one := basetypes.ExactArity(1)
	two := basetypes.ExactArity(2)
	for _, node := range []*basetypes.Node{
		{ID: "repo_a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo_a", WorkspaceID: "myapp", ArgCount: &one},
		{ID: "repo_c/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", PkgName: "repo_c", WorkspaceID: "myapp", ArgCount: &two},
		{ID: "repo_b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", PkgName: "repo_b", WorkspaceID: "myapp"},
	} {
		if err := g.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	edge := &basetypes.Edge{
		From: "repo_b/pkg.Caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeCalls, ArgCount: &two,
	}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	cr := mustNewCrossRepoResolver(t, g)
	cr.SetWorkspaceMembership(func(repoPrefix string) string { return "myapp" })
	if count := mustResolveAll(t, cr); count != 1 {
		t.Fatalf("resolved count = %d, want 1", count)
	}
	if !basetypes.IsUnresolvedTarget(edge.To) {
		t.Fatalf("target = %q, want unresolved candidate", edge.To)
	}
	if edge.Meta == nil || edge.Meta[basetypes.MetaCandidateCount] != 1 {
		t.Fatalf("candidate metadata = %#v, want one arity-compatible candidate", edge.Meta)
	}
}

// TestCrossRepositoryCandidatesKeepsOnlyDifferentRepositories verifies the package boundary.
func TestCrossRepositoryCandidatesKeepsOnlyDifferentRepositories(t *testing.T) {
	candidates := []*basetypes.Node{
		{ID: "same", RepoPrefix: "repo-a"},
		{ID: "other", RepoPrefix: "repo-b"},
		{ID: "same-fallback", PkgName: "repo-a"},
	}
	got := crossRepositoryCandidates(candidates, "repo-a")
	if len(got) != 1 || got[0].ID != "other" {
		t.Fatalf("cross-repository candidates = %#v, want other", got)
	}
}

// TestCrossRepoCallPreservesDisjointLocalCandidates verifies later providers cannot replace earlier evidence.
func TestCrossRepoCallPreservesDisjointLocalCandidates(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	caller := &basetypes.Node{ID: "repo-b/pkg.Caller", Kind: basetypes.KindFunction, Name: "Caller", RepoPrefix: "repo-b"}
	local := &basetypes.Node{ID: "repo-b/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", RepoPrefix: "repo-b"}
	remote := &basetypes.Node{ID: "repo-a/pkg.Process", Kind: basetypes.KindFunction, Name: "Process", RepoPrefix: "repo-a"}
	for _, node := range []*basetypes.Node{caller, local, remote} {
		if err := g.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	edge := &basetypes.Edge{
		From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeCalls,
		Meta: map[string]any{
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: local.ID, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "local candidate"}}}},
			basetypes.MetaCandidateCount:    1,
			basetypes.MetaCandidateSource:   "local",
		},
	}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, mustNewCrossRepoResolver(t, g)); count != 0 {
		t.Fatalf("resolved count = %d, want 0", count)
	}
	ids := candidateIDs(t, edge)
	if len(ids) != 1 || ids[0] != local.ID || edge.Meta[basetypes.MetaCandidateSource] != "local" {
		t.Fatalf("candidate metadata = %#v, want preserved local evidence", edge.Meta)
	}
}

func candidateIDs(t *testing.T, edge *basetypes.Edge) []string {
	t.Helper()
	evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(evidence))
	for _, candidate := range evidence {
		ids = append(ids, candidate.CandidateID)
	}
	return ids
}
