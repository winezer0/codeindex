package resolver

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

type receiverConstraintMode uint8

const (
	receiverConstraintInactive receiverConstraintMode = iota
	receiverConstraintSoft
	receiverConstraintHard
)

// edgeReceiverType returns the normalized receiver type evidence on an edge.
func edgeReceiverType(e *basetypes.Edge) string {
	if e == nil || e.Meta == nil {
		return ""
	}
	receiverType, _ := e.Meta[basetypes.MetaReceiverType].(string)
	return simpleTypeName(receiverType)
}

func receiverConstraintModeOf(e *basetypes.Edge) receiverConstraintMode {
	if edgeReceiverType(e) == "" {
		return receiverConstraintInactive
	}
	switch receiverEvidenceSource(e) {
	case basetypes.ReceiverEvidenceExplicitAnnotation,
		basetypes.ReceiverEvidenceTypedBinding,
		basetypes.ReceiverEvidenceFactoryReturn,
		basetypes.ReceiverEvidenceSemantic:
		return receiverConstraintHard
	case basetypes.ReceiverEvidenceWeakText:
		return receiverConstraintSoft
	default:
		return receiverConstraintInactive
	}
}

// receiverMatchedCandidate returns a candidate only when its evidence is strong.
func receiverMatchedCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) *basetypes.Node {
	candidate, origin := receiverCandidateDecision(ctx, candidates, receiverType, edge)
	if origin != basetypes.OriginASTResolved {
		return nil
	}
	return candidate
}

// receiverCandidateDecision ranks receiver candidates and rejects ties.
func receiverCandidateDecision(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) (*basetypes.Node, string) {
	mode := receiverConstraintModeOf(edge)
	if mode == receiverConstraintSoft {
		return nil, ""
	}
	var best *basetypes.Node
	bestRank := int(^uint(0) >> 1)
	bestOrigin := ""
	ambiguous := false
	for _, c := range candidates {
		if c == nil || c.Kind != basetypes.KindMethod {
			continue
		}
		rank, origin, ok := receiverCandidateRank(ctx, c, receiverType, edge)
		if ok && rank < bestRank {
			best = c
			bestRank = rank
			bestOrigin = origin
			ambiguous = false
		} else if ok && rank == bestRank && best != nil && c.ID != best.ID {
			ambiguous = true
		}
	}
	if ambiguous {
		return nil, ""
	}
	return best, bestOrigin
}

// receiverCandidateRank applies exact receiver, Go embedding, and real relations.
func receiverCandidateRank(ctx *ResolverContext, candidate *basetypes.Node, receiverType string, edge *basetypes.Edge) (int, string, bool) {
	if candidate == nil {
		return 0, "", false
	}
	candidateType := simpleTypeName(candidate.TypeName)
	receiverType = simpleTypeName(receiverType)
	if candidateType == "" || receiverType == "" {
		return 0, "", false
	}
	if candidateType == receiverType {
		if receiverCandidateScopeMatches(ctx, edge, candidate, receiverType) {
			return 0, basetypes.OriginASTResolved, true
		}
		return 0, "", false
	}
	if depth, ok := ctx.promotedMethodDepth(edge, receiverType, candidate); ok && receiverLanguage(ctx, edge, candidate) == basetypes.LanguageGo {
		return depth, basetypes.OriginASTResolved, true
	}
	if receiverRelationLanguageAllows(ctx, edge, candidate) && receiverHasScopedAncestor(ctx, edge, receiverType, candidate) {
		return 1000, basetypes.OriginASTResolved, true
	}
	return 0, "", false
}

// uniqueWeakReceiverCandidate identifies a legacy unscoped single candidate.
func uniqueWeakReceiverCandidate(ctx *ResolverContext, candidates []*basetypes.Node, receiverType string, edge *basetypes.Edge) bool {
	if ctx == nil || edge == nil || receiverType == "" || qualifiedReceiverPackage(receiverType) != "" {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil || caller.ScopeID != "" || pkgName(caller) != "" {
		return false
	}
	count := 0
	for _, candidate := range candidates {
		if candidate != nil && candidate.Kind == basetypes.KindMethod &&
			simpleTypeName(candidate.TypeName) == simpleTypeName(receiverType) {
			count++
		}
	}
	return count == 1
}

// receiverCandidateScopeMatches checks exact package or scope evidence.
func receiverCandidateScopeMatches(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, receiverType string) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	rawReceiverType := receiverType
	if edge.Meta != nil {
		if raw, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok && raw != "" {
			rawReceiverType = raw
		}
	}
	caller := ctx.nodeByID[edge.From]
	if caller == nil {
		qualifier := qualifiedReceiverPackage(rawReceiverType)
		candidatePkg := pkgName(candidate)
		return qualifier != "" && candidatePkg != "" &&
			(candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier))
	}
	if qualifier := qualifiedReceiverPackage(rawReceiverType); qualifier != "" {
		candidatePkg := pkgName(candidate)
		if candidatePkg != "" {
			return candidatePkg == qualifier || strings.HasSuffix(candidatePkg, "."+qualifier)
		}
	}
	if caller.ScopeID != "" {
		return candidate.ScopeID != "" && caller.ScopeID == candidate.ScopeID
	}
	callerPkg := pkgName(caller)
	if callerPkg != "" {
		candidatePkg := pkgName(candidate)
		return candidatePkg != "" && callerPkg == candidatePkg
	}
	return false
}

// qualifiedReceiverPackage extracts a package qualifier from a receiver type.
func qualifiedReceiverPackage(receiverType string) string {
	if index := strings.LastIndex(receiverType, "::"); index > 0 {
		return receiverType[:index]
	}
	if index := strings.LastIndex(receiverType, "."); index > 0 {
		return receiverType[:index]
	}
	return ""
}
