package resolution

import (
	"reflect"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// CandidateRefinementState classifies a monotonic candidate-set update.
type CandidateRefinementState string

const (
	RefinementInactive  CandidateRefinementState = "inactive"
	RefinementNarrowed  CandidateRefinementState = "narrowed"
	RefinementUnchanged CandidateRefinementState = "unchanged"
	RefinementExpanded  CandidateRefinementState = "expanded"
	RefinementConflict  CandidateRefinementState = "conflict"
)

// CandidateRefinement contains the stable candidates admitted by monotonic refinement.
type CandidateRefinement struct {
	Candidates []Candidate
	State      CandidateRefinementState
}

// CandidateDecision builds a deterministic unresolved or ambiguous decision.
func CandidateDecision(candidates []Candidate, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	stable := normalizeCandidates(candidates)
	addDefaultSupports(stable, evidence, origin, reason)
	return Decision{
		State: candidateResolutionState(len(stable)), Candidates: stable, Evidence: evidence,
		Origin: origin, Reason: reason, Source: reason, CandidateTotal: len(stable),
	}
}

// BoundedCandidateDecision keeps all candidates up to the limit and discards the set when it exceeds the limit.
func BoundedCandidateDecision(candidates []Candidate, limit int, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	stable := normalizeCandidates(candidates)
	addDefaultSupports(stable, evidence, origin, reason)
	if limit <= 0 {
		limit = DefaultCandidateLimit
	}
	total := len(stable)
	if total > limit {
		return Decision{
			State: basetypes.ResolutionUnresolved, Evidence: evidence, Origin: origin,
			Reason: basetypes.ResolverReasonCandidateLimitExceeded, Source: reason,
			CandidateTotal: total, CandidateLimit: limit, Truncated: true,
		}
	}
	return Decision{
		State: candidateResolutionState(len(stable)), Candidates: stable, Evidence: evidence,
		Origin: origin, Reason: reason, Source: reason, CandidateTotal: total,
		CandidateLimit: limit,
	}
}

// TruncatedCandidateDecision builds a bounded candidate decision without persisting branches.
func TruncatedCandidateDecision(total int, evidence basetypes.ResolutionEvidence, origin, reason, source string) Decision {
	if total < 0 {
		total = 0
	}
	return Decision{
		State: basetypes.ResolutionUnresolved, Evidence: evidence, Origin: origin,
		Reason: reason, Source: source, CandidateTotal: total, Truncated: true,
	}
}

// ResolvedDecision builds an exact-target decision.
func ResolvedDecision(target *basetypes.Node, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	return Decision{State: basetypes.ResolutionResolved, Target: target, Evidence: evidence, Origin: origin, Reason: reason, Source: reason}
}

// RefineCandidateSet applies the monotonic candidate-set rules without mutating an edge.
func RefineCandidateSet(candidates []Candidate, existingIDs []string, allowExpansion bool) CandidateRefinement {
	stable := normalizeCandidates(candidates)
	existing := normalizeCandidateIDs(existingIDs)
	if len(existing) == 0 {
		return CandidateRefinement{Candidates: stable, State: RefinementInactive}
	}
	intersection := intersectCandidates(stable, existing)
	if len(intersection) == 0 {
		return CandidateRefinement{State: RefinementConflict}
	}
	if allowExpansion && containsCandidateIDs(stable, existing) {
		state := RefinementExpanded
		if candidateIDsEqual(stable, existing) {
			state = RefinementUnchanged
		}
		return CandidateRefinement{Candidates: stable, State: state}
	}
	state := RefinementNarrowed
	if candidateIDsEqual(intersection, existing) {
		state = RefinementUnchanged
	}
	return CandidateRefinement{Candidates: intersection, State: state}
}

// ExistingCandidateIDs reads the stable persisted candidate set used for monotonic refinement.
func ExistingCandidateIDs(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	if evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence]); err == nil {
		ids := make([]string, 0, len(evidence))
		for _, item := range evidence {
			ids = append(ids, item.CandidateID)
		}
		return normalizeCandidateIDs(ids)
	}
	return nil
}

// Apply writes one call-target decision to the persisted main edge.
func (decision Decision) Apply(edge *basetypes.Edge) ApplyResult {
	if edge == nil {
		return ApplyResult{}
	}
	before := decisionEdgeStateOf(edge)
	if decision.State == basetypes.ResolutionResolved && decision.Target != nil {
		applyResolved(edge, decision)
	} else if edge.ResolutionState != basetypes.ResolutionResolved && edge.ResolutionState != basetypes.ResolutionExternal {
		applyCandidateDecision(edge, decision)
	}
	after := decisionEdgeStateOf(edge)
	result := ApplyResult{
		StateChanged:    before.State != after.State,
		TargetChanged:   before.To != after.To,
		MetadataChanged: !reflect.DeepEqual(before.Meta, after.Meta),
	}
	result.Changed = result.StateChanged || result.TargetChanged || result.MetadataChanged ||
		before.Evidence != after.Evidence || before.Origin != after.Origin
	result.NeedsReindex = result.Changed
	result.CandidateConflict = after.Meta != nil && after.Meta[basetypes.MetaCandidateStatus] == basetypes.CandidateStatusConflict
	return result
}
func applyResolved(edge *basetypes.Edge, decision Decision) {
	supports := resolvedSupports(edge, decision)
	edge.SetTargetID(decision.Target.ID)
	edge.ResolutionState = basetypes.ResolutionResolved
	edge.ResolutionEvidence |= decision.Evidence
	if decision.Origin != "" {
		edge.Origin = decision.Origin
	}
	clearCandidateMeta(edge)
	ensureEdgeMeta(edge)
	if len(supports) > 0 {
		edge.Meta[basetypes.MetaResolutionSupports] = supports
	} else {
		delete(edge.Meta, basetypes.MetaResolutionSupports)
	}
	setResolverReason(edge, decision.Reason)
}

func resolvedSupports(edge *basetypes.Edge, decision Decision) []basetypes.CandidateSupport {
	supports := append([]basetypes.CandidateSupport(nil), decision.Supports...)
	if len(supports) == 0 && edge != nil && edge.Meta != nil && decision.Target != nil {
		if candidates, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence]); err == nil {
			for _, candidate := range candidates {
				if candidate.CandidateID == decision.Target.ID {
					supports = candidate.Supports
					break
				}
			}
		}
	}
	if len(supports) == 0 && decision.Reason != "" {
		supports = []basetypes.CandidateSupport{{
			Origin: decision.Origin, MatchType: basetypes.CandidateMatchNameOrPath,
			ResolutionEvidence: decision.Evidence, Reason: decision.Reason,
		}}
	}
	normalized, err := basetypes.NormalizeResolutionSupports(supports)
	if err != nil {
		return nil
	}
	return normalized
}
func applyCandidateDecision(edge *basetypes.Edge, decision Decision) {
	ensureEdgeMeta(edge)
	identityExclusions, err := currentIdentityExclusions(edge, decision.Candidates)
	if err != nil {
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusConflict
		setResolverReason(edge, err.Error())
		return
	}
	decision.Exclusions = append(decision.Exclusions, identityExclusions...)
	delete(edge.Meta, basetypes.MetaResolutionSupports)
	edge.ResolutionEvidence |= decision.Evidence
	applyCandidateOrigin(edge, decision.Origin)
	if decision.Truncated {
		applyTruncatedCandidateMeta(edge, decision)
		return
	}
	candidates, existing := excludeProvenCandidateConflicts(edge, decision.Candidates, decision.Exclusions)
	refined := RefineCandidateSet(candidates, existing, decision.AllowExpansion)
	if refined.State == RefinementConflict {
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusConflict
		setResolverReason(edge, decision.Reason)
		return
	}
	writeCandidateMeta(edge, mergePersistedCandidateEvidence(edge, refined.Candidates), decision)
	if decision.Conflict {
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusConflict
	}
}
func applyTruncatedCandidateMeta(edge *basetypes.Edge, decision Decision) {
	delete(edge.Meta, basetypes.MetaCandidateEvidence)
	edge.ResolutionState = basetypes.ResolutionUnresolved
	edge.Meta[basetypes.MetaCandidateCount] = 0
	edge.Meta[basetypes.MetaCandidateTotal] = decision.CandidateTotal
	if decision.CandidateLimit > 0 {
		edge.Meta[basetypes.MetaCandidateLimit] = decision.CandidateLimit
	} else {
		delete(edge.Meta, basetypes.MetaCandidateLimit)
	}
	edge.Meta[basetypes.MetaCandidateTruncated] = true
	edge.Meta[basetypes.MetaCandidateSource] = decisionSource(decision)
	edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusTruncated
	setResolverReason(edge, decision.Reason)
}
func writeCandidateMeta(edge *basetypes.Edge, candidates []Candidate, decision Decision) {
	evidence := make([]basetypes.CandidateEvidence, 0, len(candidates))
	for _, candidate := range candidates {
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID: candidate.Node.ID, Supports: candidate.Supports,
		})
	}
	normalized, err := basetypes.NormalizeCandidateEvidence(evidence)
	if err != nil {
		edge.ResolutionState = basetypes.ResolutionUnresolved
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusConflict
		setResolverReason(edge, err.Error())
		return
	}
	edge.ResolutionState = candidateResolutionState(len(normalized))
	edge.Meta[basetypes.MetaCandidateCount] = len(normalized)
	total := decision.CandidateTotal
	if total < len(normalized) {
		total = len(normalized)
	}
	edge.Meta[basetypes.MetaCandidateTotal] = total
	if decision.CandidateLimit > 0 {
		edge.Meta[basetypes.MetaCandidateLimit] = decision.CandidateLimit
	} else {
		delete(edge.Meta, basetypes.MetaCandidateLimit)
	}
	delete(edge.Meta, basetypes.MetaCandidateTruncated)
	edge.Meta[basetypes.MetaCandidateSource] = decisionSource(decision)
	reason := decision.Reason
	if len(normalized) < 2 && !decision.Conflict && reason == basetypes.ResolverReasonAmbiguousFallback {
		reason = basetypes.ResolverReasonUnresolvedTarget
	}
	setResolverReason(edge, reason)
	if len(normalized) == 0 {
		delete(edge.Meta, basetypes.MetaCandidateEvidence)
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusUnresolved
		return
	}
	edge.Meta[basetypes.MetaCandidateEvidence] = normalized
	edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusActive
}
func candidateResolutionState(count int) basetypes.ResolutionState {
	if count > 1 {
		return basetypes.ResolutionAmbiguous
	}
	return basetypes.ResolutionUnresolved
}
func applyCandidateOrigin(edge *basetypes.Edge, origin string) {
	switch origin {
	case basetypes.OriginSpeculative:
		edge.Origin = basetypes.OriginSpeculative
	case basetypes.OriginASTResolved, basetypes.OriginLSPResolved, basetypes.OriginLSPDispatch, basetypes.OriginASTInferred:
		edge.Origin = basetypes.OriginASTInferredFallback
	case "":
		if edge.Origin == "" {
			edge.Origin = basetypes.OriginTextMatched
		}
	default:
		edge.Origin = origin
	}
}
func decisionSource(decision Decision) string {
	if decision.Source != "" {
		return decision.Source
	}
	return decision.Reason
}
func ensureEdgeMeta(edge *basetypes.Edge) {
	if edge.Meta == nil {
		edge.Meta = make(map[string]any)
	}
}
func setResolverReason(edge *basetypes.Edge, reason string) {
	ensureEdgeMeta(edge)
	if reason == "" {
		delete(edge.Meta, basetypes.MetaResolverReason)
		return
	}
	edge.Meta[basetypes.MetaResolverReason] = reason
}
func clearCandidateMeta(edge *basetypes.Edge) {
	basetypes.ClearCandidateEvidence(edge)
}

// CopyTargetSelectionEvidence replaces owned decision metadata while detaching nested candidate records.
func CopyTargetSelectionEvidence(target, source *basetypes.Edge) bool {
	if target == nil || source == nil {
		return false
	}
	before := decisionEdgeStateOf(target)
	owned := decisionEdgeStateOf(graphcopy.CloneEdge(source)).Meta
	if target.Meta == nil {
		target.Meta = make(map[string]any)
	}
	for key := range decisionEdgeStateOf(&basetypes.Edge{Meta: map[string]any{}}).Meta {
		delete(target.Meta, key)
	}
	for key, value := range owned {
		if value != nil {
			target.Meta[key] = value
		}
	}
	return !reflect.DeepEqual(before, decisionEdgeStateOf(target))
}

type decisionEdgeState struct {
	To       string
	State    basetypes.ResolutionState
	Evidence basetypes.ResolutionEvidence
	Origin   string
	Meta     map[string]any
}

func decisionEdgeStateOf(edge *basetypes.Edge) decisionEdgeState {
	state := decisionEdgeState{To: edge.To, State: edge.ResolutionState, Evidence: edge.ResolutionEvidence, Origin: edge.Origin}
	if edge.Meta == nil {
		return state
	}
	state.Meta = map[string]any{
		basetypes.MetaCandidateCount:      edge.Meta[basetypes.MetaCandidateCount],
		basetypes.MetaCandidateTotal:      edge.Meta[basetypes.MetaCandidateTotal],
		basetypes.MetaCandidateLimit:      edge.Meta[basetypes.MetaCandidateLimit],
		basetypes.MetaCandidateTruncated:  edge.Meta[basetypes.MetaCandidateTruncated],
		basetypes.MetaCandidateSource:     edge.Meta[basetypes.MetaCandidateSource],
		basetypes.MetaCandidateEvidence:   edge.Meta[basetypes.MetaCandidateEvidence],
		basetypes.MetaCandidateExclusions: edge.Meta[basetypes.MetaCandidateExclusions],
		basetypes.MetaCandidateStatus:     edge.Meta[basetypes.MetaCandidateStatus],
		basetypes.MetaResolutionSupports:  edge.Meta[basetypes.MetaResolutionSupports],
		basetypes.MetaResolverReason:      edge.Meta[basetypes.MetaResolverReason],
	}
	return state
}
