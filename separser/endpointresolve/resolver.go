package endpointresolve

import (
	"github.com/winezer0/parser/basetypes"
)

// metaConstName is the key for storing constant names in node Meta.
const metaConstName = "const_name"

// metaConstValue is the key for storing constant values in node Meta.
const metaConstValue = "const_value"

// NodeResolver is a const lookup resolver based on graph nodes.
type NodeResolver struct {
	filePath         string
	nodesByFile      map[string][]*basetypes.Node
	nodesByWorkspace map[string][]*basetypes.Node
}

// NewNodeResolver creates a node resolver within the current file scope.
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

// AddNode adds a node to the resolver index.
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

// ResolveConst looks up the constant value corresponding to an identifier within the current file scope.
func (r *NodeResolver) ResolveConst(name string) (value string, ok bool) {
	return r.ResolveConstInFile(name, r.filePath)
}

// ResolveConstInFile looks up the constant value corresponding to an identifier, prioritizing the same file, then falling back to the same parse result.
func (r *NodeResolver) ResolveConstInFile(name, filePath string) (value string, ok bool) {
	// Prioritize lookup in the same file
	if nodes, exists := r.nodesByFile[filePath]; exists {
		if v, found := searchNodes(name, nodes); found {
			return v, true
		}
	}
	// Fall back to the entire repository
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

// searchNodes searches for matching constant values in a node list.
func searchNodes(name string, nodes []*basetypes.Node) (string, bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		// Method 1: const_name/const_value stored in Meta
		if n.Meta != nil {
			if cn, ok := n.Meta[metaConstName].(string); ok && cn == name {
				if cv, ok := n.Meta[metaConstValue].(string); ok {
					return cv, true
				}
			}
		}
		// Method 2: KindConstant node with matching Name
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
		// Method 3: KindField node with matching Name, with const value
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
