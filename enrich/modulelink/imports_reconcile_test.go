package modulelink

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestProjectBindingDependenciesReconcilesOwnedEdgesAcrossBackends(t *testing.T) {
	tests := []struct {
		name string
		open func(*testing.T) BindingDependencyGraph
	}{
		{name: "memory", open: func(*testing.T) BindingDependencyGraph { return graph_memory.New() }},
		{name: "sqlite", open: func(t *testing.T) BindingDependencyGraph {
			store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "modulelink.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			return store
		}},
	}
	var snapshots [][]byte
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			graph := test.open(t)
			file, module, spec := dependencyFixture(t)
			require.NoError(t, graph.AddBatchContext(ctx, []*basetypes.Node{file, module}, nil))
			binding := testModuleBinding(file, spec.Path)

			changed, err := ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: graph, Bindings: []graph_store.ImportBinding{binding}, Specs: []manifest.Spec{spec}})
			require.NoError(t, err)
			require.Equal(t, 1, changed)
			changed, err = ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: graph, Bindings: []graph_store.ImportBinding{binding}, Specs: []manifest.Spec{spec}})
			require.NoError(t, err)
			require.Zero(t, changed)

			binding.StartLine = 9
			changed, err = ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: graph, Bindings: []graph_store.ImportBinding{binding}, Specs: []manifest.Spec{spec}})
			require.NoError(t, err)
			require.Equal(t, 2, changed)
			edges, err := graph.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
			require.NoError(t, err)
			require.Len(t, edges, 1)
			require.Equal(t, 9, edges[0].Line)
			require.Equal(t, manifestDependencyProvenance, edges[0].Meta[basetypes.MetaProvenance])
			encoded, err := json.Marshal(edges)
			require.NoError(t, err)
			snapshots = append(snapshots, encoded)

			changed, err = ProjectBindingDependencies(BindingDependencyInput{Context: ctx, Graph: graph, Specs: []manifest.Spec{spec}})
			require.NoError(t, err)
			require.Equal(t, 1, changed)
			edges, err = graph.EdgesByKindContext(ctx, basetypes.EdgeDependsOnModule)
			require.NoError(t, err)
			require.Empty(t, edges)
		})
	}
	require.Len(t, snapshots, 2)
	require.JSONEq(t, string(snapshots[0]), string(snapshots[1]))
}

func TestBuildBindingDependenciesDisambiguatesEcosystemAndVersion(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	file, firstModule, first := dependencyFixture(t)
	second := first
	second.Version = "v2.0.0"
	nodes, _ := BuildGraphArtifacts("other.mod", []manifest.Spec{second})
	secondModule := nodes[1]
	secondModule.WorkspaceID, secondModule.RepoPrefix, secondModule.ProjectID, secondModule.ScopeID = file.WorkspaceID, file.RepoPrefix, file.ProjectID, file.ScopeID
	secondModule.InitNodeID()
	require.NoError(t, graph.AddBatchContext(ctx, []*basetypes.Node{file, firstModule, secondModule}, nil))
	npm := manifest.Spec{Ecosystem: "npm", Path: first.Path, Version: "9.0.0"}

	edges, err := BuildBindingDependencies(BindingDependencyInput{Context: ctx, Graph: graph, Bindings: []graph_store.ImportBinding{testModuleBinding(file, first.Path)}, Specs: []manifest.Spec{npm, second, first}})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, basetypes.ResolverReasonAmbiguousFallback, edges[0].Meta[basetypes.MetaResolverReason])
	require.Equal(t, []string{firstModule.ID, secondModule.ID}, edges[0].Meta[basetypes.MetaCandidateIDs])
	parsed := basetypes.ToNodeFromID(edges[0].To)
	require.Equal(t, "go", parsed.Language)
	require.Empty(t, parsed.Version)
}

func TestBuildBindingDependenciesKeepsEarliestImportSite(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	file, module, spec := dependencyFixture(t)
	require.NoError(t, graph.AddBatchContext(ctx, []*basetypes.Node{file, module}, nil))
	late := testModuleBinding(file, spec.Path)
	late.StartLine = 20
	early := late
	early.StartLine = 3
	edges, err := BuildBindingDependencies(BindingDependencyInput{Context: ctx, Graph: graph, Bindings: []graph_store.ImportBinding{late, early}, Specs: []manifest.Spec{spec}})
	require.NoError(t, err)
	require.Len(t, edges, 1)
	require.Equal(t, 3, edges[0].Line)
}

func dependencyFixture(t *testing.T) (*basetypes.Node, *basetypes.Node, manifest.Spec) {
	t.Helper()
	spec := manifest.Spec{Ecosystem: "go", Path: "example.com/dependency", Version: "v1.0.0"}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	require.NoError(t, err)
	nodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec})
	module := nodes[1]
	module.WorkspaceID, module.RepoPrefix, module.ProjectID, module.ScopeID = "workspace", "repo", ".", scopeID
	module.InitNodeID()
	file := &basetypes.Node{Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go", Language: basetypes.LanguageGo, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID}
	file.InitNodeID()
	return file, module, spec
}
