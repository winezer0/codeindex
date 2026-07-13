package contracts2

import (
	"github.com/winezer0/codeindex/semantic/semtypes"
	"github.com/winezer0/parser/basetypes"
)

// LoadRegistryFromGraph 从节点源加载契约注册表。
// 接受 semtypes.Store 接口，graph_store.Store 和 semtypes.MemoryStore 均可传入。
func LoadRegistryFromGraph(src semtypes.Store, repoPrefix string) *Registry {
	if src == nil {
		return nil
	}
	all := src.GetRepoNodes(repoPrefix)
	if len(all) == 0 {
		return nil
	}
	reg := NewRegistry()
	for _, n := range all {
		if n == nil || n.Kind != basetypes.KindContract {
			continue
		}
		c := contractFromNode(n)
		if c.ID == "" {
			continue
		}
		reg.Add(c)
	}
	if reg.Count() == 0 {
		return nil
	}
	return reg
}

// contractFromNode 从图中节点解码契约。
func contractFromNode(n *basetypes.Node) Contract {
	c := Contract{
		ID:         n.ID,
		FilePath:   n.FilePath,
		RepoPrefix: n.RepoPrefix,
	}
	if n.Meta == nil {
		return c
	}

	// 解码元数据
	if v, ok := n.Meta["type"].(string); ok {
		c.Type = ContractType(v)
	}
	if v, ok := n.Meta["role"].(string); ok {
		c.Role = Role(v)
	}
	if v, ok := n.Meta["symbol_id"].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta["line"].(int); ok {
		c.Line = v
	} else if v, ok := n.Meta["line"].(int64); ok {
		c.Line = int(v)
	}
	if v, ok := n.Meta["confidence"].(float64); ok {
		c.Confidence = v
	}
	c.WorkspaceID = n.WorkspaceID
	c.ProjectID = n.ProjectID

	// 复制契约元数据
	if meta, ok := n.Meta["contract_meta"].(map[string]any); ok {
		c.Meta = meta
	}

	return c
}
