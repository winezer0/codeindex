// Package contracts builds the temporary context required for contract resolution.
package contracts

import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// BuildRegistry rebuilds a temporary Registry from KindContract nodes in the graph.
// The return value is only used for the current resolution round and is not a long-term state source.
func BuildRegistry(g memstore.Store, repoPrefix string) *contractmodel.Registry {
	reg := contractmodel.NewRegistry()
	if g == nil {
		return reg
	}
	for _, n := range ContractNodes(g, repoPrefix) {
		if n == nil || n.Kind != basetypes.KindContract {
			continue
		}
		if c := contractFromNode(n); c.ID != "" {
			attachSymbolFromEdges(g, n.ID, &c)
			reg.Add(c)
		}
	}
	return reg
}

// ContractNodes returns contract candidate nodes within the specified repository scope.
func ContractNodes(g memstore.Store, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		return g.AllNodes()
	}
	return g.GetRepoNodes(repoPrefix)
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

func attachSymbolFromEdges(g memstore.Store, contractNodeID string, c *contractmodel.Contract) {
	for _, e := range g.GetInEdges(contractNodeID) {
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
