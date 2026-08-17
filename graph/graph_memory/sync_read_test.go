package graph_memory

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Test-only aliases keep backend unit tests readable without exporting the
// removed synchronous read surface from the production Graph type.
func (g *Graph) GetNode(id string) *basetypes.Node { return g.getNode(id) }
func (g *Graph) NodeCount() int                    { return g.nodeCount() }
func (g *Graph) EdgeCount() int                    { return g.edgeCount() }
func (g *Graph) AllNodes() []*basetypes.Node       { return g.allNodes() }
func (g *Graph) AllEdges() []*basetypes.Edge       { return g.allEdges() }
func (g *Graph) Stats() graph_store.GraphStats     { return g.stats() }
func (g *Graph) EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return g.edgesByKind(kind)
}
func (g *Graph) GetFileNodes(path string) []*basetypes.Node { return g.getFileNodes(path) }
func (g *Graph) EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge] {
	return g.edgesWithUnresolvedTarget()
}
func (g *Graph) GetOutEdges(id string) []*basetypes.Edge { return g.getOutEdges(id) }
func (g *Graph) GetInEdges(id string) []*basetypes.Edge  { return g.getInEdges(id) }
func (g *Graph) GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge {
	return g.getOutEdgesByNodeIDs(ids)
}
func (g *Graph) GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge {
	return g.getInEdgesByNodeIDs(ids)
}
func (g *Graph) GetNodesByQualNames(names []string) map[string]*basetypes.Node {
	return g.getNodesByQualNames(names)
}
func (g *Graph) FindNodesByName(name string) []*basetypes.Node { return g.findNodesByName(name) }
func (g *Graph) FindNodesByNameInRepo(name, repo string) []*basetypes.Node {
	return g.findNodesByNameInRepo(name, repo)
}
func (g *Graph) FindNodesByNameContaining(name string, limit int) []*basetypes.Node {
	return g.findNodesByNameContaining(name, limit)
}
func (g *Graph) NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return g.nodesByKind(kind)
}
func (g *Graph) GetNodesByIDs(ids []string) map[string]*basetypes.Node { return g.getNodesByIDs(ids) }
func (g *Graph) FindNodesByNames(names []string) map[string][]*basetypes.Node {
	return g.findNodesByNames(names)
}
func (g *Graph) GetNodeByQualName(name string) *basetypes.Node { return g.getNodeByQualName(name) }
func (g *Graph) GetRepoNodes(repo string) []*basetypes.Node    { return g.getRepoNodes(repo) }
func (g *Graph) GetRepoEdges(repo string) []*basetypes.Edge    { return g.getRepoEdges(repo) }
func (g *Graph) RepoStats() map[string]graph_store.GraphStats  { return g.repoStats() }
func (g *Graph) RepoPrefixes() []string                        { return g.repoPrefixes() }
