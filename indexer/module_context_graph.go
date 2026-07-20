package indexer

import (
	"github.com/winezer0/codeindex/enrich/importlink"
	moduleenrich "github.com/winezer0/codeindex/enrich/module"
	"github.com/winezer0/codeindex/precontext/modules"
	"github.com/winezer0/parser/basetypes"
)

// materializeModuleContext 将 Phase0 前置模块上下文写入图。
func (idx *Indexer) materializeModuleContext() {
	if idx == nil || idx.graph == nil {
		return
	}
	idx.materializeDependencySpecs()
	idx.materializeWorkspaceContext()
	importlink.LinkModuleImportsIn(idx.graph, idx.collectImportNodes(), idx.moduleSpecs, idx.ownModulePath())
}

func (idx *Indexer) materializeDependencySpecs() {
	nodes, edges := moduleenrich.BuildGraphArtifacts("", idx.moduleSpecs)
	for _, node := range nodes {
		idx.graph.AddNode(node)
	}
	for _, edge := range edges {
		idx.graph.AddEdge(edge)
	}
}

func (idx *Indexer) materializeWorkspaceContext() {
	if idx.rootPath == "" {
		return
	}
	workspace := modules.DetectWorkspace(idx.rootPath)
	if workspace == nil {
		return
	}
	members := modules.ResolveWorkspaceMembers(idx.rootPath, workspace)
	node, edges := moduleenrich.BuildWorkspaceArtifacts(workspace, members)
	if node != nil {
		idx.graph.AddNode(node)
	}
	for _, edge := range edges {
		idx.graph.AddEdge(edge)
	}
}

func (idx *Indexer) ownModulePath() string {
	if idx.packageIndex == nil {
		return ""
	}
	return idx.packageIndex.ModulePath()
}

// collectImportNodes 返回图中的所有导入节点。
func (idx *Indexer) collectImportNodes() []*basetypes.Node {
	var nodes []*basetypes.Node
	for _, node := range idx.graph.AllNodes() {
		if node != nil && node.Kind == basetypes.KindImport {
			nodes = append(nodes, node)
		}
	}
	return nodes
}
