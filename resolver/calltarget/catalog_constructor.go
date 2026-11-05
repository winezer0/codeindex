package calltarget

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/system"
)

// resolveCatalogConstructorType materializes a visible catalog type without inventing a source constructor body.
func (r *Resolver) resolveCatalogConstructorType(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, contract system.ResolveResult) (bool, error) {
	owner := ctx.nodeByID[edge.From]
	if owner == nil {
		return false, nil
	}
	target.Name, target.TypeName, target.QualName = contract.Name, contract.Name, contract.Name
	target.PkgName, target.SystemLayer, target.ScopeID, target.IsResolved = contract.PackagePath, contract.Layer, owner.ScopeID, true
	node, err := materializeBuiltinSymbolNode(ctx.context, r.graph, target, owner)
	if err != nil {
		return false, err
	}
	if err := ensureResolverNode(ctx, r.graph, node); err != nil {
		return false, err
	}
	return applyResolvedDecision(ctx, edge, node, basetypes.EvidenceSystemCatalog, basetypes.OriginASTResolved, basetypes.ResolverReasonResolvedTarget), nil
}
