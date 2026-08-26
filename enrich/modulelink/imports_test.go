package modulelink

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestModulePathMatcherMatch verifies that the module path matcher matches by longest path prefix.
func TestModulePathMatcherMatch(t *testing.T) {
	matcher := newModulePathMatcher([]string{
		"@scope/pkg",
		"@scope/pkg/sub",
		"lodash",
		"react",
	})

	tests := []struct {
		name       string
		importPath string
		want       string
	}{
		{name: "exact", importPath: "react", want: "react"},
		{name: "nested", importPath: "lodash/fp/map", want: "lodash"},
		{name: "longest scoped", importPath: "@scope/pkg/sub/runtime", want: "@scope/pkg/sub"},
		{name: "scoped parent", importPath: "@scope/pkg/utils", want: "@scope/pkg"},
		{name: "boundary", importPath: "reactive/core", want: ""},
		{name: "empty", importPath: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, matcher.match(tt.importPath))
		})
	}
}

func TestLinkModuleImportsUsesPersistedCanonicalTarget(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "github.com/gin-gonic/gin", Version: "v1.9.0"}
	nodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec})
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)
	module := nodes[1]
	module.WorkspaceID, module.RepoPrefix, module.ProjectID, module.ScopeID = "workspace", "repo", ".", scopeID
	module.CanonicalizeID()
	importNode := &basetypes.Node{
		Kind: basetypes.KindImport, Name: "gin", FilePath: "main.go", Language: "go",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
		Meta: map[string]any{basetypes.MetaPath: spec.Path},
	}
	importNode.CanonicalizeID()
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{module, importNode}, nil))

	emitted, err := LinkModuleImportsIn(ctx, g, []*basetypes.Node{importNode}, []manifest.Spec{spec}, "")
	assert.NoError(t, err)
	assert.Equal(t, 1, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	assert.Len(t, edges, 1)
	assert.Equal(t, module.ID, edges[0].To)
}

func TestLinkModuleImportsPreservesAmbiguousCanonicalTargets(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "github.com/gin-gonic/gin", Version: "v1.9.0"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)

	nodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec})
	first := nodes[1]
	first.WorkspaceID, first.RepoPrefix, first.ProjectID, first.ScopeID = "workspace", "repo", ".", scopeID
	first.CanonicalizeID()
	second := *first
	second.FilePath = "other.mod"
	second.CanonicalizeID()
	importNode := &basetypes.Node{
		Kind: basetypes.KindImport, Name: "gin", FilePath: "main.go", Language: "go",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
		Meta: map[string]any{basetypes.MetaPath: spec.Path},
	}
	importNode.CanonicalizeID()
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{first, &second, importNode}, nil))

	emitted, err := LinkModuleImportsIn(ctx, g, []*basetypes.Node{importNode}, []manifest.Spec{spec}, "")
	assert.NoError(t, err)
	assert.Equal(t, 1, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	assert.Len(t, edges, 1)
	assert.True(t, basetypes.IsCanonicalUnresolvedTarget(edges[0].To))
	assert.Equal(t, basetypes.ResolverReasonAmbiguousFallback, edges[0].Meta[basetypes.MetaResolverReason])
	assert.Equal(t, []string{first.ID, second.ID}, edges[0].Meta[basetypes.MetaCandidateIDs])
}

func TestLinkModuleImportsPreservesMissingCanonicalTarget(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "gopkg.in/yaml.v3", Version: "v3.0.1"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)
	importNode := &basetypes.Node{
		Kind: basetypes.KindImport, Name: "yaml", FilePath: "main.go", Language: "go",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
		Meta: map[string]any{basetypes.MetaPath: spec.Path},
	}
	importNode.CanonicalizeID()
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{importNode}, nil))

	emitted, err := LinkModuleImportsIn(ctx, g, []*basetypes.Node{importNode}, []manifest.Spec{spec}, "")
	assert.NoError(t, err)
	assert.Equal(t, 1, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	assert.Len(t, edges, 1)
	assert.True(t, basetypes.IsCanonicalUnresolvedTarget(edges[0].To))
	parsed := basetypes.ParseToNode(edges[0].To)
	assert.False(t, parsed.IsResolved)
	assert.Equal(t, scopeID, parsed.ScopeID)
	assert.Equal(t, spec.Path, parsed.PkgName)
	assert.Equal(t, spec.Version, parsed.Version)
	assert.Equal(t, basetypes.OriginASTInferred, edges[0].Origin)
	assert.NotContains(t, edges[0].Meta, basetypes.MetaSpeculative)
}

func TestLinkModuleImportsIgnoresUnscopedModuleCandidate(t *testing.T) {
	spec := manifest.Spec{Ecosystem: "go", Path: "gopkg.in/yaml.v3", Version: "v3.0.1"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)

	scopedNodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec})
	scoped := scopedNodes[1]
	scoped.WorkspaceID, scoped.RepoPrefix, scoped.ProjectID, scoped.ScopeID = "workspace", "repo", ".", scopeID
	scoped.CanonicalizeID()
	unscopedNodes, _ := BuildGraphArtifacts("other.mod", []manifest.Spec{spec})
	unscoped := unscopedNodes[1]
	targets, err := moduleTargetIndexFromNodes([]*basetypes.Node{scoped, unscoped})
	assert.NoError(t, err)
	key := moduleTargetKey{ecosystem: spec.Ecosystem, path: spec.Path, version: spec.Version, scopeID: scopeID}
	assert.Equal(t, []string{scoped.ID}, targets[key])
}
