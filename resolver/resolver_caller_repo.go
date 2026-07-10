package resolver

import "github.com/winezer0/parser/basetypes"

// callerPkgName returns the PkgName of the node that owns the edge's From field.
func (r *Resolver) callerPkgName(e *basetypes.Edge) string {
	// cachedGetNode: the pre-warm batch-loads every pending edge's From
	// id, so this is a map hit during ResolveAll instead of one GetNode
	// query per edge.
	fromNode := r.cachedGetNode(e.From)
	if fromNode != nil {
		return fromNode.PkgName
	}
	return ""
}
