package typecandidate

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/declare"
)

// Resolution contains the complete type evidence for one source slot.
type Resolution struct {
	Candidates   []Candidate
	Effective    []Candidate
	Slots        []basetypes.TypeSlotFact
	Capacity     []basetypes.TypeCandidateCapacityFact
	Conflicts    []TypeConflict
	UsedFallback bool
}

// TypeConflict records distinct canonical types supported by non-fallback evidence.
type TypeConflict struct {
	CanonicalKeys []string
	Candidates    []Candidate
}

// ResolveEffectiveType reads and selects all evidence for one type slot.
func ResolveEffectiveType(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string, role basetypes.TypeCandidateRole, returnPosition int) (Resolution, error) {
	candidates, err := candidatesForRole(ctx, reader, sourceID, role)
	if err != nil {
		return Resolution{}, err
	}
	candidates = filterCandidateSlot(candidates, role, returnPosition)
	slots, err := ListTypeSlots(ctx, reader, sourceID)
	if err != nil {
		return Resolution{}, err
	}
	slots = filterTypeSlots(slots, role, returnPosition)
	capacity, err := ListTypeCandidateCapacity(ctx, reader, sourceID)
	if err != nil {
		return Resolution{}, err
	}
	capacity = filterCapacity(capacity, role, returnPosition)
	if len(candidates) == 0 && (len(slots) == 0 || slotsAllowFallback(slots)) {
		fallback, fallbackErr := fallbackCandidate(ctx, reader, sourceID, role, returnPosition)
		if fallbackErr != nil {
			return Resolution{}, fallbackErr
		}
		if fallback != nil {
			candidates = append(candidates, *fallback)
		}
	}
	resolution := ResolveCandidateSet(candidates, slots)
	resolution.Capacity = capacity
	return resolution, nil
}

// ResolveCandidateSet selects effective evidence from already loaded graph facts.
func ResolveCandidateSet(candidates []Candidate, slots []basetypes.TypeSlotFact) Resolution {
	return ResolveCandidateSetWithKey(candidates, slots, CanonicalTypeKey)
}

// CanonicalTypeKey returns the strongest storage-neutral nominal identity available.
func CanonicalTypeKey(candidate Candidate) string {
	name := candidate.Target.QualName
	if name == "" {
		name = candidate.Target.Name
	}
	if name == "" {
		return candidate.TargetID()
	}
	return candidate.Target.Language + "\x00" + candidate.Target.PkgName + "\x00" + name
}

// ResolveCandidateSetWithKey selects effective evidence and derives conflicts using a consumer-owned canonical key.
func ResolveCandidateSetWithKey(candidates []Candidate, slots []basetypes.TypeSlotFact, keyOf func(Candidate) string) Resolution {
	all := basetypes.SortTypeCandidates(candidates)
	effective := basetypes.SelectEffectiveTypes(all)
	usedFallback := false
	for _, candidate := range effective {
		if candidate.Evidence.Source == basetypes.TypeEvidenceSourceFallback {
			usedFallback = true
			break
		}
	}
	return Resolution{Candidates: all, Effective: effective, Slots: append([]basetypes.TypeSlotFact(nil), slots...), Conflicts: detectConflicts(all, keyOf), UsedFallback: usedFallback}
}

func detectConflicts(candidates []Candidate, keyOf func(Candidate) string) []TypeConflict {
	if keyOf == nil {
		return nil
	}
	keys := make(map[string]struct{})
	conflicting := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Evidence.Source == basetypes.TypeEvidenceSourceFallback {
			continue
		}
		key := keyOf(candidate)
		if key == "" {
			continue
		}
		keys[key] = struct{}{}
		conflicting = append(conflicting, candidate)
	}
	if len(keys) < 2 {
		return nil
	}
	canonicalKeys := make([]string, 0, len(keys))
	for key := range keys {
		canonicalKeys = append(canonicalKeys, key)
	}
	sort.Strings(canonicalKeys)
	return []TypeConflict{{CanonicalKeys: canonicalKeys, Candidates: conflicting}}
}

// SelectUniqueEffectiveType returns one representative when the resolution is conflict-free and all effective candidates share a non-empty canonical key.
func SelectUniqueEffectiveType(resolution Resolution, keyOf func(Candidate) string) (Candidate, bool) {
	if len(resolution.Conflicts) > 0 {
		return Candidate{}, false
	}
	var selected Candidate
	key := ""
	found := false
	for _, candidate := range resolution.Effective {
		candidateKey := keyOf(candidate)
		if candidateKey == "" {
			continue
		}
		if found && candidateKey != key {
			return Candidate{}, false
		}
		if !found {
			selected = candidate
			key = candidateKey
			found = true
		}
	}
	return selected, found
}

func candidatesForRole(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string, role basetypes.TypeCandidateRole) ([]Candidate, error) {
	switch role {
	case basetypes.TypeCandidateReturn:
		return ListReturnTypeCandidates(ctx, reader, sourceID)
	case basetypes.TypeCandidateReceiver:
		return ListReceiverTypeCandidates(ctx, reader, sourceID)
	default:
		return ListTypeCandidates(ctx, reader, sourceID)
	}
}

func filterCandidateSlot(candidates []Candidate, role basetypes.TypeCandidateRole, returnPosition int) []Candidate {
	filtered := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if role == basetypes.TypeCandidateReturn && candidate.ReturnPosition != returnPosition {
			continue
		}
		if role != basetypes.TypeCandidateReturn && candidate.Role != role && candidate.Role != basetypes.TypeCandidateValue {
			continue
		}
		candidate.Role = role
		filtered = append(filtered, candidate)
	}
	return filtered
}

func filterTypeSlots(slots []basetypes.TypeSlotFact, role basetypes.TypeCandidateRole, returnPosition int) []basetypes.TypeSlotFact {
	filtered := make([]basetypes.TypeSlotFact, 0, len(slots))
	for _, slot := range slots {
		if slot.Role != role {
			continue
		}
		if role == basetypes.TypeCandidateReturn && slot.ReturnPosition != returnPosition {
			continue
		}
		filtered = append(filtered, slot)
	}
	return filtered
}

func slotsAllowFallback(slots []basetypes.TypeSlotFact) bool {
	if len(slots) == 0 {
		return true
	}
	for _, slot := range slots {
		if slot.Annotation != basetypes.TypeAnnotationAbsent || (slot.Reason != basetypes.TypeDecisionMissingAnnotation && slot.Reason != basetypes.TypeDecisionUnboundedGeneric) {
			return false
		}
	}
	return true
}

func filterCapacity(facts []basetypes.TypeCandidateCapacityFact, role basetypes.TypeCandidateRole, returnPosition int) []basetypes.TypeCandidateCapacityFact {
	filtered := make([]basetypes.TypeCandidateCapacityFact, 0, len(facts))
	for _, fact := range facts {
		if fact.Role != role || (role == basetypes.TypeCandidateReturn && fact.ReturnPosition != returnPosition) {
			continue
		}
		filtered = append(filtered, fact)
	}
	return filtered
}

// fallbackCandidate creates a query-only unknown candidate when the language and slot allow it.
func fallbackCandidate(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string, role basetypes.TypeCandidateRole, returnPosition int) (*Candidate, error) {
	node, err := reader.GetNodeContext(ctx, sourceID)
	if err != nil || node == nil {
		return nil, err
	}
	if role == basetypes.TypeCandidateReturn {
		return returnFallbackCandidate(ctx, reader, node, returnPosition)
	}
	if !declare.AllowsUnknownFallback(node.Language, node.Kind, role) {
		return nil, nil
	}
	candidate := Candidate{
		SourceID: sourceID, Target: basetypes.ToNode{NodeKind: basetypes.KindType, Name: basetypes.TypeNameAny, Language: node.Language},
		Role: role, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceUnavailable, Source: basetypes.TypeEvidenceSourceFallback, Language: node.Language},
		Annotation: basetypes.TypeAnnotationAbsent, Classification: basetypes.UnresolvedTargetClassification(), Reason: basetypes.TypeDecisionMissingAnnotation,
	}
	return &candidate, nil
}

// returnFallbackCandidate creates an unknown return candidate only when value-return flow exists.
func returnFallbackCandidate(ctx context.Context, reader graph_store.ContextGraphReader, callable *basetypes.Node, returnPosition int) (*Candidate, error) {
	if callable == nil || returnPosition < 0 || !declare.AllowsInferredReturnFallback(callable.Language) || (callable.Kind != basetypes.KindFunction && callable.Kind != basetypes.KindMethod && callable.Kind != basetypes.KindClosure) {
		return nil, nil
	}
	edges, err := graph_store.ReadInEdgesStrict(ctx, reader, callable.ID)
	if err != nil {
		return nil, err
	}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeValueFlow || !valueFlowMatchesReturnPosition(edge, returnPosition) {
			continue
		}
		candidate := Candidate{
			SourceID: callable.ID, Target: basetypes.ToNode{NodeKind: basetypes.KindType, Name: basetypes.TypeNameAny, Language: callable.Language},
			Role: basetypes.TypeCandidateReturn, ReturnPosition: returnPosition,
			Evidence:   basetypes.TypeEvidence{Level: basetypes.TypeEvidenceUnavailable, Source: basetypes.TypeEvidenceSourceFallback, Language: callable.Language},
			Annotation: basetypes.TypeAnnotationAbsent, Classification: basetypes.UnresolvedTargetClassification(), Reason: basetypes.TypeDecisionMissingAnnotation,
		}
		return &candidate, nil
	}
	return nil, nil
}

// valueFlowMatchesReturnPosition requires explicit evidence for non-zero return slots.
func valueFlowMatchesReturnPosition(edge *basetypes.Edge, returnPosition int) bool {
	fact := basetypes.DataflowFactFromEdge(edge)
	if returnPosition == 0 {
		return !fact.HasReturnIndex || fact.ReturnIndex == 0
	}
	return fact.HasReturnIndex && fact.ReturnIndex == returnPosition
}
