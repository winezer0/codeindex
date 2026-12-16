package flowquery

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// NeighborhoodRequest describes one canonical one-sided flow query.
type NeighborhoodRequest struct {
	PreferEntrypoints bool
	RootIDs           []string
	Direction         querypolicy.Direction
	Flow              toolscontract.FlowPathRequest
}

// NeighborhoodResult preserves native evidence for adapter-specific projection.
type NeighborhoodResult struct {
	EntrypointDiscovery *toolscontract.EntrypointDiscoveryReceipt
	Query               graphquery.QueryResult
	Policy              querypolicy.Policy
	Revision            analysiscontract.Revision
	Existing            map[string]bool
}

// QueryNeighborhood executes one-sided traversal through the shared policy and endpoint boundary.
func (s *Service) QueryNeighborhood(ctx context.Context, req NeighborhoodRequest) (NeighborhoodResult, error) {
	if len(req.RootIDs) == 0 {
		return NeighborhoodResult{}, toolscontract.ErrEmptyQuery
	}
	if !supportedProfile(req.Flow.Profile) {
		return NeighborhoodResult{}, fmt.Errorf(toolscontract.FlowUnsupportedProfile, toolscontract.ErrInvalidFlowQuery, req.Flow.Profile)
	}
	if req.Direction != querypolicy.DirectionForward && req.Direction != querypolicy.DirectionReverse {
		return NeighborhoodResult{}, fmt.Errorf(toolscontract.FlowUnsupportedDirection, toolscontract.ErrInvalidFlowQuery, req.Direction)
	}
	if err := s.validateSnapshot(ctx, req.Flow.ExpectedSnapshotIdentity); err != nil {
		return NeighborhoodResult{}, err
	}
	revision, err := graph_store.CurrentAnalysisRevision(ctx, s.store)
	if err != nil {
		return NeighborhoodResult{}, err
	}
	if req.Flow.ExpectedRevision != "" && req.Flow.ExpectedRevision != revision.CacheKey() {
		return NeighborhoodResult{}, fmt.Errorf("%w: expected %s, got %s", toolscontract.ErrRevisionMismatch, req.Flow.ExpectedRevision, revision.CacheKey())
	}
	existing, err := s.ExistingEndpoints(ctx, req.RootIDs, req.Flow)
	if err != nil {
		return NeighborhoodResult{}, err
	}
	starts := existingIDs(req.RootIDs, existing)
	policy := CompilePolicy(req.Flow)
	if len(starts) == 0 {
		return NeighborhoodResult{Policy: policy, Revision: revision, Existing: existing}, nil
	}
	probe, err := s.neighborhoodEntrypoints(req, &policy)
	if err != nil {
		return NeighborhoodResult{}, err
	}
	traversal, err := s.traversal(ctx)
	if err != nil {
		return NeighborhoodResult{}, err
	}
	queried, err := traversal.QueryContext(ctx, graphquery.QueryRequest{Starts: starts, Direction: req.Direction, Policy: policy})
	if err != nil {
		return NeighborhoodResult{}, err
	}
	var discovery *toolscontract.EntrypointDiscoveryReceipt
	if probe != nil {
		probe.receipt.Truncated = queried.Truncated
		discovery = &probe.receipt
		policy.BoundaryNodeIDs = probe.boundaries(policy.BoundaryNodeIDs)
	}
	return NeighborhoodResult{Query: queried, Policy: policy, Revision: traversal.AnalysisRevision(), Existing: existing, EntrypointDiscovery: discovery}, nil
}
