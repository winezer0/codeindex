package module

import (
	"github.com/winezer0/codeindex/enrich/importlink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

// MaterializeInput 表示模块上下文图增强所需输入。
type MaterializeInput struct {
	Graph          graph_store.Store
	Specs          []manifest.Spec
	Workspace      *workspace.WorkspaceManifest
	Members        []workspace.WorkspaceMember
	OwnModulePath  string
	ManifestSource string
}

// Materialize 将 Phase0 前置模块上下文写入图。
func Materialize(input MaterializeInput) {
	if input.Graph == nil {
		return
	}
	materializeDependencySpecs(input.Graph, input.ManifestSource, input.Specs)
	materializeWorkspaceContext(input.Graph, input.Workspace, input.Members)
	importlink.LinkModuleImportsIn(input.Graph, collectImportNodes(input.Graph), input.Specs, input.OwnModulePath)
}

func materializeDependencySpecs(g graph_store.Store, filePath string, specs []manifest.Spec) {
	nodes, edges := BuildGraphArtifacts(filePath, specs)
	for _, node := range nodes {
		g.AddNode(node)
	}
	for _, edge := range edges {
		g.AddEdge(edge)
	}
}

func materializeWorkspaceContext(g graph_store.Store, ws *workspace.WorkspaceManifest, members []workspace.WorkspaceMember) {
	node, edges := BuildWorkspaceArtifacts(ws, members)
	if node != nil {
		g.AddNode(node)
	}
	for _, edge := range edges {
		g.AddEdge(edge)
	}
}

// collectImportNodes 返回图中的所有导入节点。
func collectImportNodes(g graph_store.Store) []*basetypes.Node {
	var nodes []*basetypes.Node
	for _, node := range g.AllNodes() {
		if node != nil && node.Kind == basetypes.KindImport {
			nodes = append(nodes, node)
		}
	}
	return nodes
}
