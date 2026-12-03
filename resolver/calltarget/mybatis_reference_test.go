package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
)

// TestMyBatisReferenceRejectsConflictingIdentity keeps namespace evidence within the caller's scope.
func TestMyBatisReferenceRejectsConflictingIdentity(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*basetypes.Node)
	}{
		{"namespace", func(n *basetypes.Node) { n.PkgName = "wrong.Mapper" }},
		{"language", func(n *basetypes.Node) { n.Language = basetypes.LanguageJava }},
		{"kind", func(n *basetypes.Node) { n.Kind = basetypes.KindMethod }},
		{"scope", func(n *basetypes.Node) { n.ScopeID = "other-scope" }},
		{"project", func(n *basetypes.Node) { n.ProjectID = "other-project" }},
		{"workspace", func(n *basetypes.Node) { n.WorkspaceID = "other-workspace" }},
		{"repository", func(n *basetypes.Node) { n.RepoPrefix = "other-repo" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", ScopeID: "scope", ProjectID: "project", WorkspaceID: "workspace", RepoPrefix: "repo"}
			candidate := &basetypes.Node{ID: "fragment", Name: "columns", Kind: basetypes.KindFunction, Language: basetypes.LanguageMyBatis,
				PkgName: "other.Mapper", ScopeID: caller.ScopeID, ProjectID: caller.ProjectID, WorkspaceID: caller.WorkspaceID, RepoPrefix: caller.RepoPrefix}
			test.mutate(candidate)
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, nodesByName: map[string][]*basetypes.Node{"columns": {candidate}}}
			target := basetypes.ToNode{Name: "columns", PkgName: "other.Mapper", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageMyBatis}
			edge := &basetypes.Edge{From: caller.ID, To: target.ToNodeID(), Kind: basetypes.EdgeReferences}
			original := edge.To
			require.False(t, resolveMyBatisReference(ctx, edge, target))
			require.Equal(t, original, edge.To)
		})
	}
	require.False(t, resolveMyBatisReference(nil, nil, basetypes.ToNode{}))
	require.False(t, resolveMyBatisReference(&ResolverContext{}, nil, basetypes.ToNode{}))
	require.False(t, resolveMyBatisReference(&ResolverContext{}, &basetypes.Edge{}, basetypes.ToNode{}))
	require.False(t, resolveMyBatisReference(&ResolverContext{}, &basetypes.Edge{From: "missing"}, basetypes.ToNode{PkgName: "other.Mapper", Name: "columns"}))
}
