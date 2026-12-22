package calltarget

import (
	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// constrainCallCandidates reevaluates incoming and retained targets against current call facts.
func constrainCallCandidates(ctx *ResolverContext, edge *basetypes.Edge, inputs []resolution.Candidate) ([]resolution.Candidate, []basetypes.CandidateExclusion) {
	rejected := make(map[string]bool)
	var exclusions []basetypes.CandidateExclusion
	check := func(candidate *basetypes.Node) {
		if candidate == nil || rejected[candidate.ID] {
			return
		}
		if conflict, found := callCandidateConflict(ctx, edge, candidate); found {
			rejected[candidate.ID] = true
			exclusions = append(exclusions, conflict)
		}
	}
	for _, input := range inputs {
		check(input.Node)
	}
	if ctx != nil {
		for _, id := range resolution.ExistingCandidateIDs(edge) {
			check(ctx.nodeByID[id])
		}
	}
	retained := make([]resolution.Candidate, 0, len(inputs))
	for _, input := range inputs {
		if input.Node != nil && !rejected[input.Node.ID] {
			retained = append(retained, input)
		}
	}
	if len(exclusions) > 0 {
		if edge.Meta == nil {
			edge.Meta = make(map[string]any)
		}
		appendCandidateExclusions(edge.Meta, exclusions)
	}
	return retained, exclusions
}

// callCandidateConflict distinguishes a current contradiction from missing target identity.
func callCandidateConflict(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) (basetypes.CandidateExclusion, bool) {
	if conflict, found := callresolution.CandidateIdentityConflict(edge, callerForPolicy(ctx, edge), candidate); found {
		return conflict, true
	}
	if edge == nil || candidate == nil || edge.Kind != basetypes.EdgeCalls {
		return basetypes.CandidateExclusion{}, false
	}
	conflict := basetypes.CandidateExclusion{CandidateID: candidate.ID}
	importPath := exactImportPath(edge)
	if edgeLanguage(edge) == basetypes.LanguageGo && basetypes.ToNodeFromID(edge.To).NodeKind == basetypes.KindFunction && importPath != "" && stdlib.IsStdLib(basetypes.LanguageGo, importPath) && candidate.PkgName != "" && candidate.PkgName != importPath {
		conflict.Reason, conflict.Evidence = basetypes.CandidateExclusionPackagePathConflict, basetypes.EvidenceExplicitImport
		return conflict, true
	}
	if ctx == nil || receiverConstraintModeFor(ctx, edge) != receiverConstraintHard || edge.Meta[basetypes.MetaReceiverMayVary] == true || candidate.Kind != basetypes.KindMethod || candidate.TypeName == "" {
		return conflict, false
	}
	if csharpReducedExtension(ctx, edge, candidate) && csharpExtensionReceiverCompatible(ctx, edge, candidate) {
		return conflict, false
	}
	receiver := edgeReceiverType(edge)
	if simpleTypeName(candidate.TypeName) == simpleTypeName(receiver) && qualifiedReceiverPackage(receiver) == "" {
		caller := ctx.nodeByID[edge.From]
		if caller == nil || caller.ScopeID == "" || candidate.ScopeID == "" {
			return conflict, false
		}
	}
	if _, _, compatible := receiverCandidateRank(ctx, candidate, receiver, edge); compatible {
		return conflict, false
	}
	if receiverMethodSetIncomplete(ctx, edge) {
		return conflict, false
	}
	conflict.Reason, conflict.Evidence = basetypes.CandidateExclusionReceiverTypeConflict, basetypes.EvidenceReceiverType
	return conflict, true
}

// receiverMethodSetIncomplete retains hypotheses when a declared promoted parent is not available as source.
func receiverMethodSetIncomplete(ctx *ResolverContext, edge *basetypes.Edge) bool {
	raw, _ := edge.Meta[basetypes.MetaReceiverType].(string)
	root := methodSetTypeNode(ctx, edge, raw, ctx.nodeByID[edge.From])
	if root == nil {
		return false
	}
	queue := []*basetypes.Node{root}
	seen := make(map[string]bool)
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if seen[node.ID] {
			continue
		}
		seen[node.ID] = true
		for _, relation := range ctx.outEdgesByNode[node.ID] {
			if !promotesMethods(relation) {
				continue
			}
			parent := ctx.nodeByID[relation.To]
			if parent == nil || parent.FilePath == "" || basetypes.IsCandidateNode(parent) {
				return true
			}
			queue = append(queue, parent)
		}
	}
	return false
}
