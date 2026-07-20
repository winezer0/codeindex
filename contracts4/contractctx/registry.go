// Package contractctx 构建合同解析所需的临时上下文。
package contractctx

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// BuildRegistry 从 graph 中的 KindContract 节点重建临时 Registry。
// 返回值只用于当前解析轮次，不作为长期状态源。
func BuildRegistry(g memstore.Store, repoPrefix string) *model.Registry {
	reg := model.NewRegistry()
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

// ContractNodes 返回指定仓库范围内的合同候选节点。
func ContractNodes(g memstore.Store, repoPrefix string) []*basetypes.Node {
	if repoPrefix == "" {
		return g.AllNodes()
	}
	return g.GetRepoNodes(repoPrefix)
}

func contractFromNode(n *basetypes.Node) model.Contract {
	c := model.Contract{ID: n.ID, NodeID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if id, ok := n.Meta[basetypes.MetaContractID].(string); ok && id != "" {
		c.ID = id
	}
	if v, ok := n.Meta[basetypes.MetaType].(string); ok {
		c.Type = model.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = model.Role(v)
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

func attachSymbolFromEdges(g memstore.Store, contractNodeID string, c *model.Contract) {
	for _, e := range g.GetInEdges(contractNodeID) {
		if e == nil {
			continue
		}
		switch e.Kind {
		case basetypes.EdgeProvides:
			c.SymbolID = e.From
			c.Role = model.RoleProvider
		case basetypes.EdgeConsumes:
			c.SymbolID = e.From
			c.Role = model.RoleConsumer
		}
	}
}
