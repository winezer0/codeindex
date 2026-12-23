package flowquery

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TraceResult is the canonical pre-projection result shared by all adapters.
type TraceResult struct {
	Query    graphquery.QueryResult
	Policy   querypolicy.Policy
	Revision analysiscontract.Revision
	Existing map[string]bool
}

// ExecutionResult contains the projected result and the exact policy used to produce it.
type ExecutionResult struct {
	Result toolscontract.FlowPathResult
	Policy querypolicy.Policy
}

// Query executes one canonical profile-driven path query.
func (s *Service) Query(ctx context.Context, req toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	executed, err := s.Execute(ctx, req)
	return executed.Result, err
}

// Execute runs one canonical pair query and exposes its effective policy to adapters.
func (s *Service) Execute(ctx context.Context, req toolscontract.FlowPathRequest) (ExecutionResult, error) {
	traced, err := s.Trace(ctx, req)
	if err != nil {
		return ExecutionResult{}, err
	}
	normalized := flowresult.Normalize(traced.Query, traced.Policy.IncludeEvidenceEdges)
	sources := existingIDs(req.SourceIDs, traced.Existing)
	targets := existingIDs(req.TargetIDs, traced.Existing)
	if req.Profile != basetypes.FlowTaint && req.Profile != basetypes.FlowData {
		normalized.Paths = mergeZeroHopPaths(normalized.Paths, sources, targets, traced.Policy.Budget.MaxPaths)
	}
	projected, err := s.project(ctx, projectionInput{Request: req, Policy: traced.Policy, Revision: traced.Revision, Existing: traced.Existing, Traced: normalized})
	if err != nil {
		return ExecutionResult{}, err
	}
	return ExecutionResult{Result: projected, Policy: traced.Policy}, nil
}

// Trace validates and executes one canonical pair query before protocol projection.
func (s *Service) Trace(ctx context.Context, req toolscontract.FlowPathRequest) (TraceResult, error) {
	if len(req.SourceIDs) == 0 || len(req.TargetIDs) == 0 {
		return TraceResult{}, toolscontract.ErrEmptyQuery
	}
	if !supportedProfile(req.Profile) {
		return TraceResult{}, fmt.Errorf(toolscontract.FlowUnsupportedProfile, toolscontract.ErrInvalidFlowQuery, req.Profile)
	}
	if err := s.validateSnapshot(ctx, req.ExpectedSnapshotIdentity); err != nil {
		return TraceResult{}, err
	}
	revision, err := graph_store.CurrentAnalysisRevision(ctx, s.store)
	if err != nil {
		return TraceResult{}, err
	}
	if req.ExpectedRevision != "" && req.ExpectedRevision != revision.CacheKey() {
		return TraceResult{}, fmt.Errorf("%w: expected %s, got %s", toolscontract.ErrRevisionMismatch, req.ExpectedRevision, revision.CacheKey())
	}
	ids := append(append([]string(nil), req.SourceIDs...), req.TargetIDs...)
	existing, err := s.ExistingEndpoints(ctx, ids, req)
	if err != nil {
		return TraceResult{}, err
	}
	sources := existingIDs(req.SourceIDs, existing)
	targets := existingIDs(req.TargetIDs, existing)
	policy := CompilePolicy(req)
	if len(sources) == 0 || len(targets) == 0 {
		return TraceResult{Policy: policy, Revision: revision, Existing: existing}, nil
	}
	traversal, err := s.traversal(ctx)
	if err != nil {
		return TraceResult{}, err
	}
	queried, err := traversal.QueryContext(ctx, graphquery.QueryRequest{
		Starts: sources, Targets: targets, Direction: querypolicy.DirectionForward, Policy: policy,
	})
	if err != nil {
		return TraceResult{}, err
	}
	return TraceResult{Query: queried, Policy: policy, Revision: traversal.AnalysisRevision(), Existing: existing}, nil
}

// mergeZeroHopPaths preserves the graph invariant that a node reaches itself.
func mergeZeroHopPaths(paths []graphquery.Path, sources, targets []string, maxPaths int) []graphquery.Path {
	targetSet := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		targetSet[target] = struct{}{}
	}
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if len(path.Nodes) == 1 {
			seen[path.Nodes[0]] = struct{}{}
		}
	}
	result := make([]graphquery.Path, 0, len(paths)+len(sources))
	for _, source := range sources {
		if maxPaths > 0 && len(result) >= maxPaths {
			break
		}
		if _, ok := targetSet[source]; !ok {
			continue
		}
		if _, ok := seen[source]; ok {
			continue
		}
		result = append(result, graphquery.Path{Nodes: []string{source}, State: querypolicy.StateResolved, Confidence: 1})
		seen[source] = struct{}{}
	}
	for _, path := range paths {
		if maxPaths > 0 && len(result) >= maxPaths {
			break
		}
		if len(path.Nodes) == 1 {
			if _, ok := targetSet[path.Nodes[0]]; ok {
				continue
			}
		}
		result = append(result, path)
	}
	return result
}

// CompilePolicy is the single owner of FlowPath policy defaults and request
// normalization. Adapters may call it to report the same effective query that
// the executor will use.
func CompilePolicy(req toolscontract.FlowPathRequest) querypolicy.Policy {
	profile := req.Profile
	// Public data-path queries use propagation semantics; raw relation reads remain native.
	if profile == basetypes.FlowData {
		profile = basetypes.FlowTaint
	}
	maxDepth := req.MaxDepth
	if maxDepth > 64 {
		maxDepth = 64
	}
	return querypolicy.Normalize(querypolicy.Policy{
		BoundaryNodeIDs: append([]string(nil), req.BoundaryNodeIDs...),
		Profile:         profile,
		Budget: querypolicy.Budget{
			MaxNodes: req.MaxNodes, MaxDepth: maxDepth, MaxPaths: req.Limit, MaxEdges: req.ScanBudget,
			MaxStates: req.MaxStates, MaxFanout: req.MaxFanout,
			MaxNodeOccurrences: req.MaxNodeOccurrences,
			MaxCandidates:      req.MaxCandidateBranches,
		},
		AllowedKinds:               req.EdgeKinds,
		SourceReturnIndexes:        req.SourceReturnIndexes,
		TargetArgIndexes:           req.TargetArgIndexes,
		TargetOrigins:              req.TargetOrigins,
		RouteHandlersProjection:    projectionMode(req.RouteHandlersProjection),
		MethodDispatchProjection:   projectionMode(req.MethodDispatchProjection),
		IncludeDynamicCandidates:   req.IncludeDynamicCandidates,
		IncludePotentialCandidates: req.IncludePotentialCandidates,
		Confidence:                 toConfidence(req.Confidence), IncludeEvidenceEdges: req.IncludeEvidenceEdges,
		Scope: querypolicy.GraphScope{WorkspaceID: req.WorkspaceID, RepoPrefix: req.RepoPrefix, ProjectID: req.ProjectID, ScopeID: req.ScopeID},
		TraversalBoundary: querypolicy.TraversalBoundary{
			ExternalModules: boundaryMode(req.TraversalBoundary.ExternalModules), StandardLibrary: boundaryMode(req.TraversalBoundary.StandardLibrary),
			CrossLanguage: boundaryMode(req.TraversalBoundary.CrossLanguage), SyntheticNodes: boundaryMode(req.TraversalBoundary.SyntheticNodes),
			ContractNodes: boundaryMode(req.TraversalBoundary.ContractNodes), ProjectionNodes: boundaryMode(req.TraversalBoundary.ProjectionNodes),
		},
		ReturnMode: querypolicy.ReturnTopPaths,
	})
}

func boundaryMode(value string) querypolicy.BoundaryMode {
	switch value {
	case string(querypolicy.BoundaryAllow):
		return querypolicy.BoundaryAllow
	case string(querypolicy.BoundaryDeny):
		return querypolicy.BoundaryDeny
	default:
		return querypolicy.BoundaryAuto
	}
}

func projectionMode(value string) querypolicy.ProjectionMode {
	switch value {
	case string(querypolicy.ProjectionEnabled):
		return querypolicy.ProjectionEnabled
	case string(querypolicy.ProjectionDisabled), string(querypolicy.ProjectionPersistedOnly):
		return querypolicy.ProjectionDisabled
	default:
		return querypolicy.ProjectionAuto
	}
}

func existingIDs(ids []string, existing map[string]bool) []string {
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		if existing[id] {
			result = append(result, id)
		}
	}
	return result
}

func supportedProfile(profile basetypes.FlowProfile) bool {
	return profile == basetypes.FlowCall || profile == basetypes.FlowData || profile == basetypes.FlowTaint || profile == basetypes.FlowGraph
}

func toConfidence(filter toolscontract.ConfidenceFilter) querypolicy.ConfidenceFilter {
	result := querypolicy.ConfidenceFilter{Origins: append([]string(nil), filter.Origins...)}
	for _, state := range filter.States {
		result.States = append(result.States, querypolicy.ResolutionState(state))
	}
	return result
}
