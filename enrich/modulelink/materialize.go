package modulelink

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

// MaterializeInput represents the input required for module context graph enrichment.
type MaterializeInput struct {
	Context        context.Context
	Graph          graph_store.ContextGraphWriter
	Specs          []manifest.Spec
	Workspace      *workspace.WorkspaceManifest
	Members        []workspace.WorkspaceMember
	OwnModulePath  string
	ManifestSource string
}

// Materialize writes the Phase0 pre-module context into the graph.
func Materialize(input MaterializeInput) error {
	if input.Graph == nil {
		return nil
	}
	ctx := input.Context
	if ctx == nil {
		return errors.New("modulelink: nil context")
	}
	if err := materializeDependencySpecs(ctx, input.Graph, input.ManifestSource, input.Specs); err != nil {
		return err
	}
	if err := materializeWorkspaceContext(ctx, input.Graph, input.Workspace, input.Members); err != nil {
		return err
	}
	importNodes, err := collectImportNodes(ctx, input.Graph)
	if err != nil {
		return err
	}
	_, err = LinkModuleImportsIn(ctx, input.Graph, importNodes, input.Specs, input.OwnModulePath)
	return err
}

func materializeDependencySpecs(ctx context.Context, g graph_store.ContextGraphWriter, filePath string, specs []manifest.Spec) error {
	nodes, edges := BuildGraphArtifacts(filePath, specs)
	return g.AddBatchContext(ctx, nodes, edges)
}

func materializeWorkspaceContext(ctx context.Context, g graph_store.ContextGraphWriter, ws *workspace.WorkspaceManifest, members []workspace.WorkspaceMember) error {
	node, edges := BuildWorkspaceArtifacts(ws, members)
	if node != nil {
		nodes := []*basetypes.Node{node}
		for _, member := range members {
			nodes = append(nodes, workspaceMemberNode(member.ManifestPath))
		}
		return g.AddBatchContext(ctx, nodes, edges)
	}
	return g.AddBatchContext(ctx, nil, edges)
}

// collectImportNodes returns all import nodes in the graph.
func collectImportNodes(ctx context.Context, g graph_store.ContextGraphWriter) ([]*basetypes.Node, error) {
	var nodes []*basetypes.Node
	read := func(reader graph_store.ContextReader) error {
		allNodes, err := reader.AllNodesContext(ctx)
		if err != nil {
			return err
		}
		for _, node := range allNodes {
			if node != nil && node.Kind == basetypes.KindImport {
				nodes = append(nodes, node)
			}
		}
		return nil
	}
	if provider, ok := g.(graph_store.ContextReadSessionProvider); ok {
		if err := provider.WithContextReadSession(ctx, read); err != nil {
			return nil, err
		}
	} else if err := read(g); err != nil {
		return nil, err
	}
	return nodes, nil
}
