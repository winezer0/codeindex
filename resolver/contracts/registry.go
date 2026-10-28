// Package contracts builds the temporary context required for contract resolution.
package contracts

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// BuildRegistry rebuilds a temporary Registry from KindContract nodes in the graph.
// The return value is only used for the current resolution round and is not a long-term state source.
func BuildRegistry(ctx context.Context, g graph_store.ContextReader, repoPrefix string) (*contractmodel.Registry, error) {
	reg := contractmodel.NewRegistry()
	if g == nil {
		return reg, nil
	}
	nodes, err := ContractNodes(ctx, g, repoPrefix)
	if err != nil {
		return nil, err
	}
	inEdges, err := incomingEdgesByContract(ctx, g, nodes)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n == nil || n.Kind != basetypes.KindContract {
			continue
		}
		if c := contractFromNode(n); c.ID != "" {
			attachSymbolFromEdges(inEdges[n.ID], &c)
			reg.Add(c)
		}
	}
	return reg, nil
}

// ContractNodes returns contract candidate nodes within the specified repository scope.
func ContractNodes(ctx context.Context, g graph_store.ContextReader, repoPrefix string) ([]*basetypes.Node, error) {
	if g == nil {
		return nil, nil
	}
	if repoPrefix == "" {
		var out []*basetypes.Node
		seq, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindContract)
		if err != nil {
			return nil, err
		}
		for n := range seq {
			if n != nil {
				out = append(out, n)
			}
		}
		return out, nil
	}
	nodes, err := graph_store.ReadNodesByQueryStrict(ctx, g, graph_store.NodeQuery{RepoPrefixes: []string{repoPrefix}})
	if err != nil {
		return nil, err
	}
	out := make([]*basetypes.Node, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.Kind == basetypes.KindContract {
			out = append(out, n)
		}
	}
	return out, nil
}
func contractFromNode(n *basetypes.Node) contractmodel.Contract {
	c := contractmodel.Contract{ID: n.ID, NodeID: n.ID, QualName: n.QualName, FilePath: n.FilePath, Line: n.StartLine, Column: n.StartCol, Language: n.Language, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if id, ok := n.Meta[basetypes.MetaContractID].(string); ok && id != "" {
		c.ID = id
	}
	if v, ok := n.Meta[basetypes.MetaContractType].(string); ok {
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
	if origin, ok := n.Meta[basetypes.MetaContractOrigin].(string); ok {
		c.Origin = origin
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
func incomingEdgesByContract(ctx context.Context, g graph_store.ContextReader, nodes []*basetypes.Node) (map[string][]*basetypes.Edge, error) {
	if len(nodes) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	edges, err := graph_store.ReadInEdgesByNodeIDsStrict(ctx, g, ids)
	if err != nil {
		return nil, err
	}
	return edges, nil
}
