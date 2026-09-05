package modulelink

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

// ManifestSpecGroup binds dependency facts to the manifest that declared them.
type ManifestSpecGroup struct {
	FilePath string
	Specs    []manifest.Spec
}

// MaterializeInput represents the input required for module context graph enrichment.
type MaterializeInput struct {
	Context       context.Context
	Graph         graph_store.ContextGraphWriter
	ManifestSpecs []ManifestSpecGroup
	Workspace     *workspace.WorkspaceManifest
	Members       []workspace.WorkspaceMember
	OwnModulePath string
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
	batchTargets, specs, err := materializeDependencySpecs(ctx, input.Graph, input.ManifestSpecs)
	if err != nil {
		return err
	}
	if err := materializeWorkspaceContext(ctx, input.Graph, input.Workspace, input.Members); err != nil {
		return err
	}
	importNodes, err := collectImportNodes(ctx, input.Graph)
	if err != nil {
		return err
	}
	importNodes = filterImportNodesByScopes(importNodes, batchTargets)
	_, err = linkModuleImportsWithTargets(ctx, input.Graph, importNodes, specs, input.OwnModulePath, batchTargets)
	return err
}
func materializeDependencySpecs(ctx context.Context, g graph_store.ContextGraphWriter, groups []ManifestSpecGroup) (map[moduleTargetKey][]string, []manifest.Spec, error) {
	var allNodes []*basetypes.Node
	var allEdges []*basetypes.Edge
	var specs []manifest.Spec
	for _, group := range groups {
		if len(group.Specs) == 0 {
			continue
		}
		if strings.TrimSpace(group.FilePath) == "" {
			return nil, nil, fmt.Errorf("modulelink: manifest path is empty")
		}
		nodes, edges := BuildGraphArtifacts(group.FilePath, group.Specs)
		allNodes = append(allNodes, nodes...)
		allEdges = append(allEdges, edges...)
		specs = append(specs, group.Specs...)
	}
	if len(allNodes) == 0 && len(allEdges) == 0 {
		return map[moduleTargetKey][]string{}, specs, nil
	}
	if err := g.AddBatchContext(ctx, allNodes, allEdges); err != nil {
		return nil, nil, err
	}
	targets, err := moduleTargetIndexFromNodes(allNodes)
	return targets, specs, err
}
func filterImportNodesByScopes(nodes []*basetypes.Node, targets map[moduleTargetKey][]string) []*basetypes.Node {
	if len(nodes) == 0 || len(targets) == 0 {
		return nodes
	}
	scopes := make(map[string]struct{})
	for key := range targets {
		if key.scopeID != "" {
			scopes[key.scopeID] = struct{}{}
		}
	}
	if len(scopes) == 0 {
		return nodes
	}
	filtered := make([]*basetypes.Node, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if _, ok := scopes[node.ScopeID]; ok {
			filtered = append(filtered, node)
		}
	}
	return filtered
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
		allNodes, err := graph_store.ReadAllNodesStrict(ctx, reader)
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
