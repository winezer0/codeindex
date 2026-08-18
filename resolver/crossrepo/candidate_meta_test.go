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
