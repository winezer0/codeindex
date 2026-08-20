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

	assert.Contains(t, []string{"repo_a/pkg.Process", "repo_c/pkg.Process"}, edge.To)
	assert.Equal(t, 2, edge.Meta[basetypes.MetaCandidateCount])
	assert.Equal(t, []string{"repo_a/pkg.Process", "repo_c/pkg.Process"}, edge.Meta[basetypes.MetaCandidateIDs])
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
	if edge.To != "repo_c/pkg.Process" {
		t.Fatalf("target = %q, want repo_c/pkg.Process", edge.To)
	}
	if edge.Meta != nil && edge.Meta[basetypes.MetaCandidateCount] != nil {
		t.Fatalf("incompatible candidate was retained in metadata: %#v", edge.Meta)
	}
}
