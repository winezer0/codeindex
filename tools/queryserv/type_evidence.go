package queryserv

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graphquery/typecandidate"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// QueryNodeTypeEvidence resolves a parameter/value slot or callable return slots through the single-slot operation.
// The caller's Session holds the same graph/overlay read lease throughout role discovery and resolution.
func (s *Service) QueryNodeTypeEvidence(ctx context.Context, request toolscontract.NodeTypeEvidenceRequest) (toolscontract.NodeTypeEvidenceResult, error) {
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.NodeTypeEvidenceResult{}, err
	}
	if request.SourceID == "" {
		return toolscontract.NodeTypeEvidenceResult{}, toolscontract.ErrEmptyQuery
	}
	node, err := s.store.GetNodeContext(ctx, request.SourceID)
	if err != nil {
		return toolscontract.NodeTypeEvidenceResult{}, err
	}
	if node == nil {
		return toolscontract.NodeTypeEvidenceResult{}, toolscontract.ErrNodeNotFound
	}
	requests, err := s.nodeTypeEvidenceRequests(ctx, node)
	if err != nil {
		return toolscontract.NodeTypeEvidenceResult{}, err
	}
	result := toolscontract.NodeTypeEvidenceResult{SnapshotIdentity: identity, Views: make([]toolscontract.TypeEvidenceView, 0, len(requests))}
	for _, slot := range requests {
		slot.Mode = request.Mode
		resolution, err := s.ResolveTypeEvidence(ctx, slot)
		if err != nil {
			return toolscontract.NodeTypeEvidenceResult{}, err
		}
		if typeEvidenceResultEmpty(resolution) {
			continue
		}
		result.Views = append(result.Views, toolscontract.TypeEvidenceView{Role: slot.Role, ReturnPosition: slot.ReturnPosition, Result: resolution})
	}
	if err := ctx.Err(); err != nil {
		return toolscontract.NodeTypeEvidenceResult{}, err
	}
	return result, nil
}

// nodeTypeEvidenceRequests selects role semantics before resolving evidence.
func (s *Service) nodeTypeEvidenceRequests(ctx context.Context, node *basetypes.Node) ([]toolscontract.TypeResolutionRequest, error) {
	if node.Kind == basetypes.KindParam {
		return []toolscontract.TypeResolutionRequest{{SourceID: node.ID, Role: basetypes.TypeCandidateParameter}}, nil
	}
	if basetypes.IsCallableNodeKind(node.Kind) {
		return s.returnTypeEvidenceRequests(ctx, node.ID)
	}
	return []toolscontract.TypeResolutionRequest{{SourceID: node.ID, Role: basetypes.TypeCandidateValue}}, nil
}

// returnTypeEvidenceRequests retains slot zero and all explicitly declared or inferred return positions.
func (s *Service) returnTypeEvidenceRequests(ctx context.Context, sourceID string) ([]toolscontract.TypeResolutionRequest, error) {
	positions := map[int]struct{}{0: {}}
	candidates, err := typecandidate.ListReturnTypeCandidates(ctx, s.store, sourceID)
	if err != nil {
		return nil, err
	}
	for _, candidate := range candidates {
		positions[candidate.ReturnPosition] = struct{}{}
	}
	slots, err := typecandidate.ListTypeSlots(ctx, s.store, sourceID)
	if err != nil {
		return nil, err
	}
	for _, slot := range slots {
		if slot.Role == basetypes.TypeCandidateReturn {
			positions[slot.ReturnPosition] = struct{}{}
		}
	}
	capacity, err := typecandidate.ListTypeCandidateCapacity(ctx, s.store, sourceID)
	if err != nil {
		return nil, err
	}
	for _, fact := range capacity {
		if fact.Role == basetypes.TypeCandidateReturn {
			positions[fact.ReturnPosition] = struct{}{}
		}
	}
	ordered := make([]int, 0, len(positions))
	for position := range positions {
		ordered = append(ordered, position)
	}
	sort.Ints(ordered)
	requests := make([]toolscontract.TypeResolutionRequest, 0, len(ordered))
	for _, position := range ordered {
		requests = append(requests, toolscontract.TypeResolutionRequest{SourceID: sourceID, Role: basetypes.TypeCandidateReturn, ReturnPosition: position})
	}
	return requests, nil
}

// typeEvidenceResultEmpty identifies an absent result without suppressing fallback or diagnostic evidence.
func typeEvidenceResultEmpty(result toolscontract.TypeResolutionResult) bool {
	return len(result.Candidates) == 0 && len(result.Effective) == 0 && len(result.Slots) == 0 &&
		len(result.Capacity) == 0 && len(result.Conflicts) == 0 && !result.UsedFallback
}
