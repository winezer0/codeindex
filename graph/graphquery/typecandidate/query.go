package typecandidate

import (
	"context"
	"encoding/json"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// Candidate is the shared storage-neutral type candidate contract.
type Candidate = basetypes.TypeCandidate

// ListTypeCandidates lists persisted declaration and inference candidates for a value.
func ListTypeCandidates(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string) ([]Candidate, error) {
	return listCandidates(ctx, reader, sourceID, false)
}

// ListReturnTypeCandidates lists return candidates ordered by slot and evidence.
func ListReturnTypeCandidates(ctx context.Context, reader graph_store.ContextGraphReader, callableID string) ([]Candidate, error) {
	return listCandidates(ctx, reader, callableID, true)
}

// ListTypeSlots returns declarations that intentionally have no unique nominal target.
func ListTypeSlots(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string) ([]basetypes.TypeSlotFact, error) {
	node, err := reader.GetNodeContext(ctx, sourceID)
	if err != nil || node == nil || node.Meta == nil {
		return nil, err
	}
	raw, ok := node.Meta[basetypes.MetaTypeSlots]
	if !ok {
		return nil, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var slots []basetypes.TypeSlotFact
	if err := json.Unmarshal(data, &slots); err != nil {
		return nil, err
	}
	for _, slot := range slots {
		if err := basetypes.ValidateTypeSlotFact(slot); err != nil {
			return nil, err
		}
	}
	return slots, nil
}

// ListTypeCandidateCapacity returns provider-local admission diagnostics for a source node.
func ListTypeCandidateCapacity(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string) ([]basetypes.TypeCandidateCapacityFact, error) {
	node, err := reader.GetNodeContext(ctx, sourceID)
	if err != nil || node == nil || node.Meta == nil {
		return nil, err
	}
	raw, ok := node.Meta[basetypes.MetaTypeCandidateCapacity]
	if !ok {
		return nil, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var facts []basetypes.TypeCandidateCapacityFact
	if err := json.Unmarshal(data, &facts); err != nil {
		return nil, err
	}
	for _, fact := range facts {
		if err := basetypes.ValidateTypeCandidateCapacityFact(fact); err != nil {
			return nil, err
		}
	}
	return facts, nil
}

// ListReceiverTypeCandidates lists inferred candidates for a receiver value.
func ListReceiverTypeCandidates(ctx context.Context, reader graph_store.ContextGraphReader, receiverID string) ([]Candidate, error) {
	candidates, err := listCandidates(ctx, reader, receiverID, false)
	for index := range candidates {
		candidates[index].Role = basetypes.TypeCandidateReceiver
	}
	return candidates, err
}

func listCandidates(ctx context.Context, reader graph_store.ContextGraphReader, sourceID string, returns bool) ([]Candidate, error) {
	edges, err := graph_store.ReadOutEdgesStrict(ctx, reader, sourceID)
	if err != nil {
		return nil, err
	}
	var result []Candidate
	for i, edge := range edges {
		if !matchesCandidateEdge(edge, returns) {
			continue
		}
		if result == nil {
			// Count only matching neighbors. Most outgoing relations of a
			// callable describe the body, not its result types.
			size := 1
			for _, other := range edges[i+1:] {
				if matchesCandidateEdge(other, returns) {
					size++
				}
			}
			result = make([]Candidate, 0, size)
		}
		role := basetypes.TypeCandidateValue
		if returns {
			role = basetypes.TypeCandidateReturn
		}
		candidate := CandidateFromEdge(sourceID, edge, role)
		if targetNode, targetErr := reader.GetNodeContext(ctx, edge.To); targetErr != nil {
			return nil, targetErr
		} else if targetNode != nil {
			candidate.Target.ID = targetNode.ID
			candidate.Target.NodeKind = targetNode.Kind
			candidate.Target.Name = targetNode.Name
			candidate.Target.QualName = targetNode.QualName
			candidate.Target.PkgName = targetNode.PkgName
			candidate.Target.Language = targetNode.Language
			candidate.Target.IsResolved = true
		}
		if err := basetypes.ValidateTypeCandidate(candidate); err != nil {
			return nil, err
		}
		result = append(result, candidate)
	}
	return basetypes.SortTypeCandidates(result), nil
}

// matchesCandidateEdge excludes unrelated outgoing relations before allocation.
func matchesCandidateEdge(edge *basetypes.Edge, returns bool) bool {
	if edge == nil {
		return false
	}
	switch edge.Kind {
	case basetypes.EdgeReturns:
		return returns
	case basetypes.EdgeTypedAs:
		return !returns
	case basetypes.EdgeTypeCandidate:
		isReturn := basetypes.TypeCandidateRole(metaString(edge.Meta, basetypes.MetaTypeCandidateRole)) == basetypes.TypeCandidateReturn
		return isReturn == returns
	default:
		return false
	}
}

// CandidateFromEdge adapts one persisted relation to the shared candidate contract.
func CandidateFromEdge(sourceID string, edge *basetypes.Edge, defaultRole basetypes.TypeCandidateRole) Candidate {
	evidence := basetypes.TypeEvidence{Level: basetypes.TypeEvidenceLevel(metaString(edge.Meta, basetypes.MetaTypeEvidence)), Source: metaString(edge.Meta, basetypes.MetaTypeEvidenceSource)}
	if evidence.Level == "" {
		if edge.Kind == basetypes.EdgeTypeCandidate {
			evidence.Level = basetypes.TypeEvidenceInferred
		} else {
			evidence.Level = basetypes.TypeEvidenceDeclared
		}
	}
	position := 0
	if value, ok := edge.Meta[basetypes.MetaReturnPosition].(int); ok {
		position = value
	}
	target := basetypes.ToNodeFromID(edge.To)
	if target.ID == "" {
		target.ID = edge.To
	}
	role := defaultRole
	if value := metaString(edge.Meta, basetypes.MetaTypeCandidateRole); value != "" {
		role = basetypes.TypeCandidateRole(value)
	}
	return Candidate{
		SourceID: sourceID, Target: target, Role: role, ReturnPosition: position,
		Raw: metaString(edge.Meta, basetypes.MetaDeclaredType), Evidence: evidence,
		Annotation:     basetypes.TypeAnnotationState(metaString(edge.Meta, basetypes.MetaTypeAnnotationState)),
		Classification: basetypes.TargetClassification{ModuleClass: edge.TargetModuleClass, State: edge.ResolutionState, Relation: edge.TargetRelation, Evidence: edge.ResolutionEvidence, Boundary: edge.CallBoundaryKind},
		Reason:         basetypes.TypeDecisionReason(metaString(edge.Meta, basetypes.MetaTypeDecisionReason)),
	}
}

func metaString(meta map[string]any, key string) string {
	value, _ := meta[key].(string)
	return value
}
