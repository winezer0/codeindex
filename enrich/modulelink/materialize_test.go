package modulelink

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

func TestMaterializeContext(t *testing.T) {
	graph := graph_memory.New()
	var discoveredFiles []string
	input := MaterializeInput{
		Context: context.Background(), Graph: graph,
		ManifestSpecs: []ManifestSpecGroup{{FilePath: "go.mod", Specs: []manifest.Spec{{Ecosystem: "go", Path: "example.com/dependency", Version: "v1.0.0"}},
			ParserContext: &basetypes.ParserContext{Module: &basetypes.ModuleContext{Dependencies: map[string]string{"example.com/dependency": "v1.0.0"}}}}},
		Workspace: &workspace.WorkspaceManifest{Ecosystem: workspace.WorkspaceNPM, ManifestPath: "package.json"},
		Members:   []workspace.WorkspaceMember{{ManifestPath: "packages/app/package.json", Dir: "packages/app"}},
		ClassifyDiscoveredFile: func(node *basetypes.Node) {
			require.Equal(t, basetypes.KindFile, node.Kind)
			discoveredFiles = append(discoveredFiles, node.FilePath)
		},
	}
	require.NoError(t, MaterializeContext(input))
	modules, err := graph.NodesByKindContext(t.Context(), basetypes.KindModule)
	require.NoError(t, err)
	require.Len(t, modules, 1)
	require.Equal(t, "example.com/dependency", modules[0].PkgName)
	require.Equal(t, basetypes.ModuleDependency, modules[0].ModuleClass)
	require.Equal(t, []string{"go.mod", "packages/app/package.json"}, discoveredFiles)
	packages, err := graph.NodesByKindContext(t.Context(), basetypes.KindPackage)
	require.NoError(t, err)
	require.Len(t, packages, 1)
}

func TestMaterializeContextBoundaries(t *testing.T) {
	tests := []struct {
		name    string
		input   MaterializeInput
		wantErr string
	}{
		{name: "nil graph", input: MaterializeInput{Context: context.Background()}},
		{name: "nil context", input: MaterializeInput{Graph: graph_memory.New()}, wantErr: "modulelink: nil context"},
		{name: "empty manifest path", input: MaterializeInput{Context: context.Background(), Graph: graph_memory.New(), ManifestSpecs: []ManifestSpecGroup{{Specs: []manifest.Spec{{Ecosystem: "go", Path: "example.com/dependency"}}}}}, wantErr: "modulelink: manifest path is empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := MaterializeContext(tt.input)
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.EqualError(t, err, tt.wantErr)
			}
		})
	}
}
