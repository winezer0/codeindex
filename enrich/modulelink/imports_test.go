package modulelink

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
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

func TestGroupBindingsByScopeUsesCompleteScopeIdentity(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{WorkspaceID: "w1", RepoPrefix: "repo", ProjectID: ".", ScopeID: "shared"},
		{WorkspaceID: "w2", RepoPrefix: "repo", ProjectID: ".", ScopeID: "shared"},
	}
	assert.Len(t, groupBindingsByScope(bindings), 2)
}
func TestProjectBindingDependenciesUsesPersistedCanonicalTarget(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "github.com/gin-gonic/gin", Version: "v1.9.0"}
	nodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec}, nil)
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)
	module := nodes[1]
	module.WorkspaceID, module.RepoPrefix, module.ProjectID, module.ScopeID = "workspace", "repo", ".", scopeID
	module.InitNodeID()
	fileNode := &basetypes.Node{
		Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: "go",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
	}
	fileNode.InitNodeID()
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{module, fileNode}, nil))
	binding := testModuleBinding(fileNode, spec.Path)
	emitted, err := ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: g, Bindings: []graph_store.ImportBinding{binding, binding}, Specs: []manifest.Spec{spec}})
	assert.NoError(t, err)
	assert.Equal(t, 1, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	assert.Len(t, edges, 1)
	assert.Equal(t, fileNode.ID, edges[0].From)
	assert.Equal(t, module.ID, edges[0].To)
	supports, decodeErr := basetypes.DecodeResolutionSupports(edges[0].Meta[basetypes.MetaResolutionSupports])
	assert.NoError(t, decodeErr)
	if assert.Len(t, supports, 1) {
		assert.Equal(t, basetypes.CandidateMatchModuleIdentity, supports[0].MatchType)
		assert.Equal(t, basetypes.EvidenceModuleBinding, supports[0].ResolutionEvidence)
	}
}
func TestProjectBindingDependenciesPreservesAmbiguousCanonicalTargets(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "github.com/gin-gonic/gin", Version: "v1.9.0"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)
	nodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec}, nil)
	first := nodes[1]
	first.WorkspaceID, first.RepoPrefix, first.ProjectID, first.ScopeID = "workspace", "repo", ".", scopeID
	first.InitNodeID()
	second := *first
	second.FilePath = "other.mod"
	second.InitNodeID()
	fileNode := &basetypes.Node{
		Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: "go",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
	}
	fileNode.InitNodeID()
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{first, &second, fileNode}, nil))
	emitted, err := ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: g, Bindings: []graph_store.ImportBinding{testModuleBinding(fileNode, spec.Path)}, Specs: []manifest.Spec{spec}})
	assert.NoError(t, err)
	assert.Equal(t, 1, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	assert.Len(t, edges, 1)
	assert.True(t, edges[0].HasUnresolvedTarget())
	assert.NoError(t, edges[0].ValidateUnresolvedTarget())
	assert.Equal(t, basetypes.ResolverReasonAmbiguousFallback, edges[0].Meta[basetypes.MetaResolverReason])
	candidateIDs := []string{first.ID, second.ID}
	slices.Sort(candidateIDs)
	assert.Equal(t, candidateIDs, moduleCandidateIDs(edges[0]))
}

func moduleCandidateIDs(edge *basetypes.Edge) []string {
	values, _ := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value.CandidateID)
	}
	return result
}
func TestProjectBindingDependenciesPreservesMissingCanonicalTarget(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "gopkg.in/yaml.v3", Version: "v3.0.1"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)
	fileNode := &basetypes.Node{
		Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: "go",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
	}
	fileNode.InitNodeID()
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{fileNode}, nil))
	emitted, err := ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: g, Bindings: []graph_store.ImportBinding{testModuleBinding(fileNode, spec.Path)}, Specs: []manifest.Spec{spec}})
	assert.NoError(t, err)
	assert.Equal(t, 1, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	assert.Len(t, edges, 1)
	assert.True(t, edges[0].HasUnresolvedTarget())
	assert.NoError(t, edges[0].ValidateUnresolvedTarget())
	parsed, unresolved := edges[0].UnresolvedTargetInfo()
	assert.True(t, unresolved)
	assert.False(t, parsed.IsResolved)
	assert.Equal(t, scopeID, parsed.ScopeID)
	assert.Equal(t, spec.Path, parsed.PkgName)
	assert.Equal(t, spec.Version, parsed.Version)
	assert.Equal(t, basetypes.OriginASTInferred, edges[0].Origin)
}

func testModuleBinding(fileNode *basetypes.Node, importPath string) graph_store.ImportBinding {
	return graph_store.ImportBinding{WorkspaceID: fileNode.WorkspaceID, RepoPrefix: fileNode.RepoPrefix, ProjectID: fileNode.ProjectID, ScopeID: fileNode.ScopeID, FilePath: fileNode.FilePath, Language: fileNode.Language, ImportPath: importPath, StartLine: 1}
}
func TestModuleTargetIndexIgnoresUnscopedCandidate(t *testing.T) {
	spec := manifest.Spec{Ecosystem: "go", Path: "gopkg.in/yaml.v3", Version: "v3.0.1"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	assert.NoError(t, err)
	scopedNodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec}, nil)
	scoped := scopedNodes[1]
	scoped.WorkspaceID, scoped.RepoPrefix, scoped.ProjectID, scoped.ScopeID = "workspace", "repo", ".", scopeID
	scoped.InitNodeID()
	unscopedNodes, _ := BuildGraphArtifacts("other.mod", []manifest.Spec{spec}, nil)
	unscoped := unscopedNodes[1]
	targets, err := moduleTargetIndexFromNodes([]*basetypes.Node{scoped, unscoped})
	assert.NoError(t, err)
	key := moduleTargetKey{ecosystem: spec.Ecosystem, path: spec.Path, version: spec.Version, scopeID: scopeID}
	assert.Equal(t, []string{scoped.ID}, targets[key])
}

func TestProjectBindingDependenciesIsolatesScopes(t *testing.T) {
	ctx := context.Background()
	g := graph_memory.New()
	spec := manifest.Spec{Ecosystem: "go", Path: "example.com/dependency", Version: "v1.0.0"}
	firstScope, err := scope.BuildScopeID("workspace", "repo", "first")
	assert.NoError(t, err)
	secondScope, err := scope.BuildScopeID("workspace", "repo", "second")
	assert.NoError(t, err)
	makeNodes := func(projectID, scopeID string) (*basetypes.Node, *basetypes.Node) {
		artifacts, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec}, nil)
		module := artifacts[1]
		module.WorkspaceID, module.RepoPrefix, module.ProjectID, module.ScopeID = "workspace", "repo", projectID, scopeID
		module.InitNodeID()
		file := &basetypes.Node{Kind: basetypes.KindFile, Name: "main.go", FilePath: projectID + "/main.go", Language: "go", WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: projectID, ScopeID: scopeID}
		file.InitNodeID()
		return file, module
	}
	firstFile, firstModule := makeNodes("first", firstScope)
	secondFile, secondModule := makeNodes("second", secondScope)
	assert.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{firstFile, firstModule, secondFile, secondModule}, nil))
	emitted, err := ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: g, Bindings: []graph_store.ImportBinding{testModuleBinding(secondFile, spec.Path), testModuleBinding(firstFile, spec.Path)}, Specs: []manifest.Spec{spec}})
	assert.NoError(t, err)
	assert.Equal(t, 2, emitted)
	edges, err := g.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
	assert.NoError(t, err)
	actual := map[string]string{}
	for _, edge := range edges {
		actual[edge.From] = edge.To
	}
	assert.Equal(t, map[string]string{firstFile.ID: firstModule.ID, secondFile.ID: secondModule.ID}, actual)
}
