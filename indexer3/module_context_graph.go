package indexer3

import (
	"github.com/winezer0/codeindex/indexer3/internal/modulegraph"
	"github.com/winezer0/codeindex/precontext/modules"
	"github.com/winezer0/codeindex/resolver3/imports"
	"github.com/winezer0/parser/basetypes"
)

// materializeModuleContext 将 Phase0 前置模块上下文写入图。
func (idx *Indexer3) materializeModuleContext() {
	if idx == nil || idx.graph == nil {
		return
	}
	idx.materializeDependencySpecs()
	idx.materializeWorkspaceContext()
	imports.LinkModuleImportsIn(idx.graph, idx.collectImportNodes(), idx.moduleSpecs, idx.ownModulePath())
}

func (idx *Indexer3) materializeDependencySpecs() {
	nodes, edges := modulegraph.BuildGraphArtifacts("", idx.moduleSpecs)
	for _, node := range nodes {
		idx.graph.AddNode(node)
	}
	for _, edge := range edges {
		idx.graph.AddEdge(edge)
	}
}

func (idx *Indexer3) materializeWorkspaceContext() {
	if idx.rootPath == "" {
		return
	}
	workspace := modules.DetectWorkspace(idx.rootPath)
	if workspace == nil {
		return
	}
	members := modules.ResolveWorkspaceMembers(idx.rootPath, workspace)
	node, edges := modulegraph.BuildWorkspaceArtifacts(workspace, members)
	if node != nil {
		idx.graph.AddNode(node)
	}
	for _, edge := range edges {
		idx.graph.AddEdge(edge)
	}
}

func (idx *Indexer3) ownModulePath() string {
	if idx.packageIndex == nil {
		return ""
	}
	return idx.packageIndex.ModulePath()
}

// collectImportNodes 返回图中的所有导入节点。
func (idx *Indexer3) collectImportNodes() []*basetypes.Node {
	var nodes []*basetypes.Node
	for _, node := range idx.graph.AllNodes() {
		if node != nil && node.Kind == basetypes.KindImport {
			nodes = append(nodes, node)
		}
	}
	return nodes
}
