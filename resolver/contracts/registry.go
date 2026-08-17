// Package contracts builds the temporary context required for contract resolution.
package contracts

import (
	"context"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// BuildRegistry rebuilds a temporary Registry from KindContract nodes in the graph.
// The return value is only used for the current resolution round and is not a long-term state source.
func BuildRegistry(g memstore.ContextStore, repoPrefix string) *contractmodel.Registry {
	reg := contractmodel.NewRegistry()
	if g == nil {
		return reg
	}
	nodes := ContractNodes(g, repoPrefix)
	inEdges := incomingEdgesByContract(g, nodes)
	for _, n := range nodes {
		if n == nil || n.Kind != basetypes.KindContract {
			continue
		}
		if c := contractFromNode(n); c.ID != "" {
			attachSymbolFromEdges(inEdges[n.ID], &c)
			reg.Add(c)
		}
	}
	return reg
}

// ContractNodes returns contract candidate nodes within the specified repository scope.
func ContractNodes(g memstore.ContextStore, repoPrefix string) []*basetypes.Node {
	if g == nil {
		return nil
	}
	if repoPrefix == "" {
		var out []*basetypes.Node
		for n := range memstore.ReadNodesByKind(context.Background(), g, basetypes.KindContract) {
			if n != nil {
				out = append(out, n)
			}
		}
		return out
	}
	nodes := memstore.ReadRepoNodes(context.Background(), g, repoPrefix)
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Kind == basetypes.KindContract {
			out = append(out, n)
		}
	}
	return out
}

func contractFromNode(n *basetypes.Node) contractmodel.Contract {
	c := contractmodel.Contract{ID: n.ID, NodeID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if id, ok := n.Meta[basetypes.MetaContractID].(string); ok && id != "" {
		c.ID = id
	}
	if v, ok := n.Meta[basetypes.MetaType].(string); ok {
		c.Type = contractmodel.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = contractmodel.Role(v)
	}
	if v, ok := n.Meta[basetypes.MetaSymbolID].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta[basetypes.MetaLine].(int); ok {
		c.Line = v
	}
	if v, ok := n.Meta[basetypes.MetaConfidence].(float64); ok {
		c.Confidence = v
	}
	if v, ok := n.Meta[basetypes.MetaContractMeta].(map[string]any); ok {
		c.Meta = v
	}
	c.WorkspaceID = n.WorkspaceID
	c.ProjectID = n.ProjectID
	c.PkgName = n.PkgName
	return c
}

func attachSymbolFromEdges(edges []*basetypes.Edge, c *contractmodel.Contract) {
	for _, e := range edges {
		if e == nil {
			continue
		}
		switch e.Kind {
		case basetypes.EdgeProvides:
			c.SymbolID = e.From
			c.Role = contractmodel.RoleProvider
		case basetypes.EdgeConsumes:
			c.SymbolID = e.From
			c.Role = contractmodel.RoleConsumer
		}
	}
}

func incomingEdgesByContract(g memstore.ContextStore, nodes []*basetypes.Node) map[string][]*basetypes.Edge {
	if len(nodes) == 0 {
		return nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	if batch, ok := any(g).(interface {
		GetInEdgesByNodeIDs([]string) map[string][]*basetypes.Edge
	}); ok {
		return batch.GetInEdgesByNodeIDs(ids)
	}
	edges, _ := g.GetInEdgesByNodeIDsContext(context.Background(), ids)
	return edges
}
