package resolution

import (
	"reflect"
	"sort"

	"github.com/winezer0/parser/basetypes"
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
	return Decision{
		State: candidateResolutionState(len(stable)), Candidates: stable, Evidence: evidence,
		Origin: origin, Reason: reason, Source: reason, CandidateTotal: len(stable),
	}
}

// BoundedCandidateDecision keeps all candidates up to the limit and discards the set when it exceeds the limit.
func BoundedCandidateDecision(candidates []Candidate, limit int, evidence basetypes.ResolutionEvidence, origin, reason string) Decision {
	stable := normalizeCandidates(candidates)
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
	if ids, ok := edge.Meta[basetypes.MetaCandidateIDs].([]string); ok {
		return normalizeCandidateIDs(ids)
	}
	if evidence, ok := edge.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence); ok {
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
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return ApplyResult{}
	}
	before := decisionEdgeStateOf(edge)
	if decision.State == basetypes.ResolutionResolved && decision.Target != nil {
		applyResolved(edge, decision)
	} else if edge.ResolutionState != basetypes.ResolutionResolved && !basetypes.IsResolvedTarget(edge.To) {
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
	edge.To = decision.Target.ID
	edge.ResolutionState = basetypes.ResolutionResolved
	edge.ResolutionEvidence |= decision.Evidence
	if decision.Origin != "" {
		edge.Origin = decision.Origin
	}
	clearCandidateMeta(edge)
	setResolverReason(edge, decision.Reason)
}
func applyCandidateDecision(edge *basetypes.Edge, decision Decision) {
	ensureEdgeMeta(edge)
	edge.ResolutionEvidence |= decision.Evidence
	applyMonotonicOrigin(edge, decision.Origin)
	if decision.Truncated {
		applyTruncatedCandidateMeta(edge, decision)
		return
	}
	refined := RefineCandidateSet(decision.Candidates, ExistingCandidateIDs(edge), decision.AllowExpansion)
	if refined.State == RefinementConflict {
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusConflict
		setResolverReason(edge, decision.Reason)
		return
	}
	writeCandidateMeta(edge, mergePersistedCandidateEvidence(edge, refined.Candidates), decision)
}
func applyTruncatedCandidateMeta(edge *basetypes.Edge, decision Decision) {
	delete(edge.Meta, basetypes.MetaCandidateIDs)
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
	ids := make([]string, 0, len(candidates))
	evidence := make([]basetypes.CandidateEvidence, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.Node.ID)
		evidence = append(evidence, basetypes.CandidateEvidence{
			CandidateID: candidate.Node.ID, Rank: candidate.Rank, MatchType: candidate.MatchType, Reason: candidate.Reason,
			ImportPath: candidate.ImportPath, ImportedName: candidate.ImportedName,
		})
	}
	edge.ResolutionState = candidateResolutionState(len(ids))
	edge.Meta[basetypes.MetaCandidateCount] = len(ids)
	total := decision.CandidateTotal
	if total < len(ids) {
		total = len(ids)
	}
	edge.Meta[basetypes.MetaCandidateTotal] = total
	if decision.CandidateLimit > 0 {
		edge.Meta[basetypes.MetaCandidateLimit] = decision.CandidateLimit
	} else {
		delete(edge.Meta, basetypes.MetaCandidateLimit)
	}
	delete(edge.Meta, basetypes.MetaCandidateTruncated)
	edge.Meta[basetypes.MetaCandidateSource] = decisionSource(decision)
	setResolverReason(edge, decision.Reason)
	if len(ids) == 0 {
		delete(edge.Meta, basetypes.MetaCandidateIDs)
		delete(edge.Meta, basetypes.MetaCandidateEvidence)
		edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusUnresolved
		return
	}
	edge.Meta[basetypes.MetaCandidateIDs] = ids
	edge.Meta[basetypes.MetaCandidateEvidence] = evidence
	edge.Meta[basetypes.MetaCandidateStatus] = basetypes.CandidateStatusActive
}
func normalizeCandidates(candidates []Candidate) []Candidate {
	byID := make(map[string]Candidate, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node == nil || candidate.Node.ID == "" || !basetypes.IsCallableNodeKind(candidate.Node.Kind) {
			continue
		}
		if existing, exists := byID[candidate.Node.ID]; exists {
			byID[candidate.Node.ID] = mergeCandidates(existing, candidate)
			continue
		}
		byID[candidate.Node.ID] = candidate
	}
	result := make([]Candidate, 0, len(byID))
	for _, candidate := range byID {
		result = append(result, candidate)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Rank != result[j].Rank {
			return result[i].Rank > result[j].Rank
		}
		return result[i].Node.ID < result[j].Node.ID
	})
	return result
}
func normalizeCandidateIDs(ids []string) []string {
	seen := make(map[string]struct{}, len(ids))
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func mergeCandidates(existing, incoming Candidate) Candidate {
	stronger := incoming.Rank > existing.Rank
	if stronger {
		existing.Rank = incoming.Rank
	}
	if stronger && incoming.MatchType != "" {
		existing.MatchType = incoming.MatchType
	} else if existing.MatchType == "" {
		existing.MatchType = incoming.MatchType
	}
	if stronger && incoming.Reason != "" {
		existing.Reason = incoming.Reason
	} else if existing.Reason == "" {
		existing.Reason = incoming.Reason
	}
	if stronger && incoming.ImportPath != "" {
		existing.ImportPath = incoming.ImportPath
	} else if existing.ImportPath == "" {
		existing.ImportPath = incoming.ImportPath
	}
	if stronger && incoming.ImportedName != "" {
		existing.ImportedName = incoming.ImportedName
	} else if existing.ImportedName == "" {
		existing.ImportedName = incoming.ImportedName
	}
	return existing
}

func mergePersistedCandidateEvidence(edge *basetypes.Edge, candidates []Candidate) []Candidate {
	if edge == nil || edge.Meta == nil {
		return candidates
	}
	byID := make(map[string]Candidate)
	switch values := edge.Meta[basetypes.MetaCandidateEvidence].(type) {
	case []basetypes.CandidateEvidence:
		for _, value := range values {
			byID[value.CandidateID] = Candidate{Rank: value.Rank, MatchType: value.MatchType, Reason: value.Reason, ImportPath: value.ImportPath, ImportedName: value.ImportedName}
		}
	case []any:
		for _, raw := range values {
			value, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			candidateID, _ := value["candidate_id"].(string)
			if candidateID == "" {
				continue
			}
			rank := 0
			if rawRank, ok := value["rank"].(float64); ok {
				rank = int(rawRank)
			} else if rawRank, ok := value["rank"].(int); ok {
				rank = rawRank
			}
			byID[candidateID] = Candidate{Rank: rank, MatchType: stringValue(value["match_type"]), Reason: stringValue(value["reason"]), ImportPath: stringValue(value["import_path"]), ImportedName: stringValue(value["imported_name"])}
		}
	}
	for index, candidate := range candidates {
		if previous, ok := byID[candidate.Node.ID]; ok {
			candidates[index] = mergeCandidates(previous, candidate)
			candidates[index].Node = candidate.Node
		}
	}
	return candidates
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}
func intersectCandidates(candidates []Candidate, existingIDs []string) []Candidate {
	wanted := make(map[string]struct{}, len(existingIDs))
	for _, id := range existingIDs {
		wanted[id] = struct{}{}
	}
	result := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if _, exists := wanted[candidate.Node.ID]; exists {
			result = append(result, candidate)
		}
	}
	return result
}
func containsCandidateIDs(candidates []Candidate, ids []string) bool {
	contained := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		contained[candidate.Node.ID] = struct{}{}
	}
	for _, id := range ids {
		if _, exists := contained[id]; !exists {
			return false
		}
	}
	return true
}
func candidateIDsEqual(candidates []Candidate, ids []string) bool {
	if len(candidates) != len(ids) {
		return false
	}
	for index, candidate := range candidates {
		if candidate.Node.ID != ids[index] {
			return false
		}
	}
	return true
}
func candidateResolutionState(count int) basetypes.ResolutionState {
	if count > 1 {
		return basetypes.ResolutionAmbiguous
	}
	return basetypes.ResolutionUnresolved
}
func applyMonotonicOrigin(edge *basetypes.Edge, origin string) {
	if origin != "" && (edge.Origin == "" || basetypes.OriginScore(origin) >= basetypes.OriginScore(edge.Origin)) {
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
	if edge.Meta == nil {
		return
	}
	delete(edge.Meta, basetypes.MetaCandidateCount)
	delete(edge.Meta, basetypes.MetaCandidateIDs)
	delete(edge.Meta, basetypes.MetaCandidateSource)
	delete(edge.Meta, basetypes.MetaCandidateEvidence)
	delete(edge.Meta, basetypes.MetaCandidateStatus)
	delete(edge.Meta, basetypes.MetaCandidateTotal)
	delete(edge.Meta, basetypes.MetaCandidateLimit)
	delete(edge.Meta, basetypes.MetaCandidateTruncated)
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
		basetypes.MetaCandidateCount:     edge.Meta[basetypes.MetaCandidateCount],
		basetypes.MetaCandidateTotal:     edge.Meta[basetypes.MetaCandidateTotal],
		basetypes.MetaCandidateLimit:     edge.Meta[basetypes.MetaCandidateLimit],
		basetypes.MetaCandidateTruncated: edge.Meta[basetypes.MetaCandidateTruncated],
		basetypes.MetaCandidateIDs:       append([]string(nil), ExistingCandidateIDs(edge)...),
		basetypes.MetaCandidateSource:    edge.Meta[basetypes.MetaCandidateSource],
		basetypes.MetaCandidateEvidence:  edge.Meta[basetypes.MetaCandidateEvidence],
		basetypes.MetaCandidateStatus:    edge.Meta[basetypes.MetaCandidateStatus],
		basetypes.MetaResolverReason:     edge.Meta[basetypes.MetaResolverReason],
	}
	return state
}
