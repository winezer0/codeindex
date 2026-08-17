package graph_sqlite

import (
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Test-only aliases keep backend unit tests focused on persistence behavior.
// The production Store no longer exports synchronous read methods.
func (s *Store) GetNode(id string) *basetypes.Node             { return s.getNode(id) }
func (s *Store) GetNodeByQualName(name string) *basetypes.Node { return s.getNodeByQualName(name) }
func (s *Store) FindNodesByName(name string) []*basetypes.Node { return s.findNodesByName(name) }
func (s *Store) FindNodesByNameInRepo(name, repo string) []*basetypes.Node {
	return s.findNodesByNameInRepo(name, repo)
}
func (s *Store) FindNodesByNameContaining(name string, limit int) []*basetypes.Node {
	return s.findNodesByNameContaining(name, limit)
}
func (s *Store) GetFileNodes(path string) []*basetypes.Node   { return s.getFileNodes(path) }
func (s *Store) GetRepoNodes(repo string) []*basetypes.Node   { return s.getRepoNodes(repo) }
func (s *Store) AllNodes() []*basetypes.Node                  { return s.allNodes() }
func (s *Store) GetOutEdges(id string) []*basetypes.Edge      { return s.getOutEdges(id) }
func (s *Store) GetInEdges(id string) []*basetypes.Edge       { return s.getInEdges(id) }
func (s *Store) AllEdges() []*basetypes.Edge                  { return s.allEdges() }
func (s *Store) GetRepoEdges(repo string) []*basetypes.Edge   { return s.getRepoEdges(repo) }
func (s *Store) NodeCount() int                               { return s.nodeCount() }
func (s *Store) EdgeCount() int                               { return s.edgeCount() }
func (s *Store) Stats() graph_store.GraphStats                { return s.stats() }
func (s *Store) RepoStats() map[string]graph_store.GraphStats { return s.repoStats() }
func (s *Store) RepoPrefixes() []string                       { return s.repoPrefixes() }
func (s *Store) EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return s.edgesByKind(kind)
}
func (s *Store) NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return s.nodesByKind(kind)
}
func (s *Store) EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge] {
	return s.edgesWithUnresolvedTarget()
}
func (s *Store) GetNodesByIDs(ids []string) map[string]*basetypes.Node { return s.getNodesByIDs(ids) }
func (s *Store) FindNodesByNames(names []string) map[string][]*basetypes.Node {
	return s.findNodesByNames(names)
}
func (s *Store) GetNodesByQualNames(names []string) map[string]*basetypes.Node {
	return s.getNodesByQualNames(names)
}
func (s *Store) GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge {
	return s.getOutEdgesByNodeIDs(ids)
}
func (s *Store) GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge {
	return s.getInEdgesByNodeIDs(ids)
}
