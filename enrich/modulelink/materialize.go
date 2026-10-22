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
	// ParserContext shares the import classification facts for this manifest's module.
	ParserContext *basetypes.ParserContext
}

// MaterializeInput represents the input required for module context graph enrichment.
type MaterializeInput struct {
	Context       context.Context
	Graph         graph_store.ContextGraphWriter
	ManifestSpecs []ManifestSpecGroup
	Workspace     *workspace.WorkspaceManifest
	Members       []workspace.WorkspaceMember
	// ClassifyDiscoveredFile is called only for known manifest/member file nodes.
	ClassifyDiscoveredFile func(*basetypes.Node)
}

// MaterializeContext writes manifest and workspace context without projecting import dependencies.
func MaterializeContext(input MaterializeInput) error {
	if input.Graph == nil {
		return nil
	}
	ctx := input.Context
	if ctx == nil {
		return errors.New("modulelink: nil context")
	}
	_, _, err := materializeDependencySpecs(ctx, input.Graph, input.ManifestSpecs, input.ClassifyDiscoveredFile)
	if err != nil {
		return err
	}
	if err := materializeWorkspaceContext(ctx, input.Graph, input.Workspace, input.Members, input.ClassifyDiscoveredFile); err != nil {
		return err
	}
	return nil
}
func materializeDependencySpecs(ctx context.Context, g graph_store.ContextGraphWriter, groups []ManifestSpecGroup, classifyFile func(*basetypes.Node)) (map[moduleTargetKey][]string, []manifest.Spec, error) {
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
		nodes, edges := BuildGraphArtifacts(group.FilePath, group.Specs, group.ParserContext)
		if classifyFile != nil && len(nodes) > 0 {
			classifyFile(nodes[0])
		}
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
func materializeWorkspaceContext(ctx context.Context, g graph_store.ContextGraphWriter, ws *workspace.WorkspaceManifest, members []workspace.WorkspaceMember, classifyFile func(*basetypes.Node)) error {
	node, edges := BuildWorkspaceArtifacts(ws, members)
	if node != nil {
		nodes := []*basetypes.Node{node}
		for _, member := range members {
			file := workspaceMemberNode(member.ManifestPath)
			if classifyFile != nil {
				classifyFile(file)
			}
			nodes = append(nodes, file)
		}
		return g.AddBatchContext(ctx, nodes, edges)
	}
	return g.AddBatchContext(ctx, nil, edges)
}
