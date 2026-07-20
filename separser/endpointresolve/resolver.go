package endpointresolve

import (
	"github.com/winezer0/parser/basetypes"
)

// metaConstName 是节点 Meta 中存储常量名的键。
const metaConstName = "const_name"

// metaConstValue 是节点 Meta 中存储常量值的键。
const metaConstValue = "const_value"

// NodeResolver 基于图节点的 const 查找解析器。
type NodeResolver struct {
	filePath         string
	nodesByFile      map[string][]*basetypes.Node
	nodesByWorkspace map[string][]*basetypes.Node
}

// NewNodeResolver 创建当前文件作用域内的节点解析器。
func NewNodeResolver(filePath string, nodes []*basetypes.Node) *NodeResolver {
	r := &NodeResolver{
		filePath:         filePath,
		nodesByFile:      make(map[string][]*basetypes.Node),
		nodesByWorkspace: make(map[string][]*basetypes.Node),
	}
	for _, n := range nodes {
		r.AddNode(n)
	}
	return r
}

// AddNode 添加节点到解析器索引。
func (r *NodeResolver) AddNode(n *basetypes.Node) {
	if n == nil {
		return
	}
	r.nodesByFile[n.FilePath] = append(r.nodesByFile[n.FilePath], n)
	if n.WorkspaceID != "" {
		r.nodesByWorkspace[n.WorkspaceID] = append(r.nodesByWorkspace[n.WorkspaceID], n)
		return
	}
	r.nodesByWorkspace[n.RepoPrefix] = append(r.nodesByWorkspace[n.RepoPrefix], n)
}

// ResolveConst 查找当前文件作用域内标识符对应的常量值。
func (r *NodeResolver) ResolveConst(name string) (value string, ok bool) {
	return r.ResolveConstInFile(name, r.filePath)
}

// ResolveConstInFile 查找标识符对应的常量值，优先同文件，然后同次解析结果兜底。
func (r *NodeResolver) ResolveConstInFile(name, filePath string) (value string, ok bool) {
	// 优先同文件查找
	if nodes, exists := r.nodesByFile[filePath]; exists {
		if v, found := searchNodes(name, nodes); found {
			return v, true
		}
	}
	// 全仓库兜底
	for fp, nodes := range r.nodesByFile {
		if fp == filePath {
			continue
		}
		if v, found := searchNodes(name, nodes); found {
			return v, true
		}
	}
	return "", false
}

// searchNodes 在节点列表中搜索匹配的常量值。
func searchNodes(name string, nodes []*basetypes.Node) (string, bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		// 方式1: Meta 中存储 const_name/const_value
		if n.Meta != nil {
			if cn, ok := n.Meta[metaConstName].(string); ok && cn == name {
				if cv, ok := n.Meta[metaConstValue].(string); ok {
					return cv, true
				}
			}
		}
		// 方式2: KindConstant 节点且 Name 匹配
		if n.Kind == basetypes.KindConstant && n.Name == name {
			if n.Meta != nil {
				if cv, ok := n.Meta[metaConstValue].(string); ok {
					return cv, true
				}
				if cv, ok := n.Meta[basetypes.MetaValue].(string); ok {
					return cv, true
				}
			}
		}
		// 方式3: KindField 节点且 Name 匹配，带 const value
		if n.Kind == basetypes.KindField && n.Name == name {
			if n.Meta != nil {
				if cv, ok := n.Meta[metaConstValue].(string); ok {
					return cv, true
				}
				if cv, ok := n.Meta[basetypes.MetaValue].(string); ok {
					return cv, true
				}
			}
		}
	}
	return "", false
}
