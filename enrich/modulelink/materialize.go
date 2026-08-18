package modulelink

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

// MaterializeInput represents the input required for module context graph enrichment.
type MaterializeInput struct {
	Context        context.Context
	Graph          graph_store.Store
	Specs          []manifest.Spec
	Workspace      *workspace.WorkspaceManifest
	Members        []workspace.WorkspaceMember
	OwnModulePath  string
	ManifestSource string
}

// Materialize writes the Phase0 pre-module context into the graph.
func Materialize(input MaterializeInput) {
	if input.Graph == nil {
		return
	}
	ctx := input.Context
	if ctx == nil {
		ctx = context.Background()
	}
	materializeDependencySpecs(ctx, input.Graph, input.ManifestSource, input.Specs)
	materializeWorkspaceContext(ctx, input.Graph, input.Workspace, input.Members)
	LinkModuleImportsIn(ctx, input.Graph, collectImportNodes(ctx, input.Graph), input.Specs, input.OwnModulePath)
}

func materializeDependencySpecs(ctx context.Context, g graph_store.Store, filePath string, specs []manifest.Spec) {
	nodes, edges := BuildGraphArtifacts(filePath, specs)
	_ = g.AddBatchContext(ctx, nodes, edges)
}

func materializeWorkspaceContext(ctx context.Context, g graph_store.Store, ws *workspace.WorkspaceManifest, members []workspace.WorkspaceMember) {
	node, edges := BuildWorkspaceArtifacts(ws, members)
	if node != nil {
		_ = g.AddBatchContext(ctx, []*basetypes.Node{node}, edges)
		return
	}
	_ = g.AddBatchContext(ctx, nil, edges)
}

// collectImportNodes returns all import nodes in the graph.
func collectImportNodes(ctx context.Context, g graph_store.Store) []*basetypes.Node {
	var nodes []*basetypes.Node
	for _, node := range graph_store.MustReadAllNodes(ctx, g) {
		if node != nil && node.Kind == basetypes.KindImport {
			nodes = append(nodes, node)
		}
	}
	return nodes
}
