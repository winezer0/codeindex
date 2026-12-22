package calltarget

import (
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// resolveMyBatisReference applies mapper namespace identity before any generic name fallback.
func resolveMyBatisReference(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) bool {
	if ctx == nil || edge == nil || target.PkgName == "" || target.Name == "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		return false
	}
	var candidates []*basetypes.Node
	for _, node := range ctx.nodesByName[target.Name] {
		if node.Language == basetypes.LanguageMyBatis && node.Kind == target.NodeKind &&
			node.PkgName == target.PkgName && node.ScopeID == caller.ScopeID && sameImportScope(caller, node) {
			candidates = append(candidates, node)
		}
	}
	if len(candidates) == 1 {
		return rewriteResolvedTarget(ctx, edge, candidates[0])
	}
	if len(candidates) > 1 {
		return annotateRelationCandidateEvidence(ctx, edge, candidates, resolution.Support(basetypes.CandidateMatchImportPath,
			basetypes.ResolverReasonAmbiguousFallback, edge.Origin, basetypes.EvidenceExplicitImport, target.PkgName, target.Name))
	}
	return false
}
