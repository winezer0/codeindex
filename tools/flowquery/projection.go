package flowquery

import (
	"context"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/queryprojection"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/parser/contenthash"
)

var errPathIdentityCollision = errors.New("flow query: distinct paths share a native identity")

type projectionInput struct {
	Request   toolscontract.FlowPathRequest
	Policy    querypolicy.Policy
	Revision  analysiscontract.Revision
	Existing  map[string]bool
	Traced    flowresult.Result
	RootEdges map[string][]*basetypes.Edge
}

// project materializes one evidence set for pair and neighborhood consumers.
func (s *Service) project(ctx context.Context, input projectionInput) (toolscontract.FlowPathResult, error) {
	req, policy, revision, existing, traced := input.Request, input.Policy, input.Revision, input.Existing, input.Traced
	identities := &flowIdentityCache{}
	filter := newScopeFilter(req)
	snapshotIdentity, err := graph_store.CurrentSnapshotIdentity(ctx, s.store)
	if err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Profile: req.Profile,
			Budget:            projectBudget(policy.Budget),
			AnalysisRevision:  revision,
			SnapshotIdentity:  snapshotIdentity,
			Stats:             projectStats(traced.Stats),
			ScannedNodes:      traced.Stats.VisitedStates,
			ScannedEdges:      traced.Stats.TraversedEdges,
			Truncated:         traced.Truncated,
			LowerBound:        traced.LowerBound,
			TruncationReasons: append([]string(nil), traced.Reasons...),
			TruncationDepth:   traced.Depth,
		},
	}
	if len(result.TruncationReasons) == 0 {
		result.TruncationReasons = append([]string(nil), traced.Stats.TruncationReasons...)
	}
	if len(traced.Stats.TruncationReasons) > 0 {
		result.TruncationReason = traced.Stats.TruncationReasons[len(traced.Stats.TruncationReasons)-1]
		if result.TruncationReason == graphquery.TruncationMaxEdges {
			result.TruncationReason = toolscontract.TruncationReasonScanBudget
		}
	}
	pathIdentities := make(map[string]toolscontract.GraphPath)
	for _, path := range traced.Paths {
		classification := classifyFlowPath(req, path)
		if classification == "" {
			continue
		}
		matched, err := s.pathMatchesScope(ctx, path.Nodes, filter)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if !matched {
			continue
		}
		converted := toolscontract.GraphPath{NodeIDs: append([]string(nil), path.Nodes...), Confidence: path.Confidence, State: string(path.State), Classification: classification, LowerBound: traced.LowerBound}
		for _, edge := range path.Edges {
			converted.Edges = append(converted.Edges, edgeInfo(edge))
			converted.Explanations = append(converted.Explanations, edgeDescription(edge.Kind))
		}
		converted.ID, err = identities.cache().PathID(converted)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if err := registerProjectedPath(pathIdentities, converted); err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		result.Paths = append(result.Paths, converted)
	}
	for _, path := range traced.PotentialPaths {
		if req.Profile == basetypes.FlowTaint || req.Profile == basetypes.FlowData {
			edges := append(append([]*basetypes.Edge(nil), path.PrefixEdges...), path.BoundaryEdge)
			if !graphquery.HasValueFlowEvidence(graphquery.Path{Edges: edges}) {
				continue
			}
		}
		matched, err := s.pathMatchesScope(ctx, scopeRelevantIDs(path.PrefixNodes, path.BoundaryEdge), filter)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if !matched {
			continue
		}
		converted := toolscontract.PotentialPath{PrefixNodes: append([]string(nil), path.PrefixNodes...), Status: path.Status, Confidence: path.Confidence, ResolverReason: path.ResolverReason, CandidateEvidence: append([]basetypes.CandidateEvidence(nil), path.CandidateEvidence...), BoundaryRef: boundaryRef(path.BoundaryEdge)}
		for _, edge := range path.PrefixEdges {
			converted.PrefixEdges = append(converted.PrefixEdges, edgeInfo(edge))
		}
		if path.BoundaryEdge != nil {
			boundary := edgeInfo(path.BoundaryEdge)
			converted.BoundaryEdge = &boundary
		}
		proof := append([]toolscontract.EdgeInfo(nil), converted.PrefixEdges...)
		if converted.BoundaryEdge != nil {
			proof = append(proof, *converted.BoundaryEdge)
		}
		identity, err := identities.sequence(proof)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		converted.ID = stableEvidenceID("boundary", strings.Join(converted.PrefixNodes, "\x00"), identity)
		result.PotentialPaths = append(result.PotentialPaths, converted)
	}
	for _, gap := range traced.Gaps {
		matched, err := s.pathMatchesScope(ctx, gapScopeIDs(gap), filter)
		if err != nil {
			return toolscontract.FlowPathResult{}, err
		}
		if !matched {
			continue
		}
		converted := gapInfo(gap)
		boundaryIdentity := ""
		if converted.BoundaryEdge != nil {
			boundaryIdentity, err = identities.sequence([]toolscontract.EdgeInfo{*converted.BoundaryEdge})
			if err != nil {
				return toolscontract.FlowPathResult{}, err
			}
		}
		converted.ID = stableEvidenceID("gap", string(converted.Nature), basetypes.ValueFlowDiagnosticIdentity(converted.Diagnostic), converted.Code, string(converted.Scope), converted.From, converted.To, converted.BreakpointNodeID, strings.Join(converted.PrefixNodeIDs, "\x00"), converted.TargetNodeID, string(converted.Kind), strings.Join(converted.CandidateNodeIDs, "\x00"), boundaryIdentity)
		result.Gaps = append(result.Gaps, converted)
	}
	result.EffectiveOptions = effectiveOptions(req.FlowQueryOptions, policy)
	for _, edges := range input.RootEdges {
		for _, edge := range edges {
			result.Edges = append(result.Edges, edgeInfo(edge))
		}
	}
	if err := s.materializeEvidenceCached(ctx, &result.FlowEvidence, existing, identities); err != nil {
		return toolscontract.FlowPathResult{}, err
	}
	result.Pairs = pairResults(req.SourceIDs, req.TargetIDs, existing, result)
	return result, nil
}

// registerProjectedPath detects a collision before consumers can combine distinct paths by ID.
func registerProjectedPath(index map[string]toolscontract.GraphPath, path toolscontract.GraphPath) error {
	existing, found := index[path.ID]
	if !found {
		index[path.ID] = path
		return nil
	}
	equal, err := toolscontract.SameEvidencePath(existing, path)
	if err != nil {
		return err
	}
	if !equal {
		return errPathIdentityCollision
	}
	return nil
}

func classifyFlowPath(req toolscontract.FlowPathRequest, path graphquery.Path) string {
	switch req.Profile {
	case basetypes.FlowCall:
		return toolscontract.FlowPathExecutionOnly
	case basetypes.FlowTaint, basetypes.FlowData:
		if !graphquery.HasValueFlowEvidence(path) {
			return ""
		}
		proof := path.ValueProof
		if proof == "" {
			proof = graphquery.ValueProofOf(path)
		}
		if proof == basetypes.ValueProofVerified && pathHasBoundSource(req, path) && pathHasBoundTarget(req, path) {
			return toolscontract.FlowPathVerified
		}
		return toolscontract.FlowPathCandidate
	default:
		return toolscontract.FlowPathCandidate
	}
}

func pathHasBoundSource(req toolscontract.FlowPathRequest, path graphquery.Path) bool {
	if len(path.Nodes) == 0 {
		return false
	}
	source := path.Nodes[0]
	allowed, constrained := req.SourceReturnIndexes[source]
	if !constrained || len(allowed) == 0 {
		return routePathHasRequestSource(source, path) || callablePathHasRequestSource(source, path)
	}
	for _, edge := range path.Edges {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || edge.From != source {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.HasReturnIndex && containsIndex(allowed, fact.ReturnIndex) && dataflowEdgeHasCallSite(fact) {
			return true
		}
	}
	return false
}

func callablePathHasRequestSource(callableID string, path graphquery.Path) bool {
	for _, edge := range path.Edges {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if fact.CallerCallable == callableID && graphquery.IsRequestBindingCategory(fact.SemanticCategory) && fact.HasReturnIndex && dataflowEdgeHasCallSite(fact) {
			return true
		}
	}
	return false
}

func routePathHasRequestSource(routeID string, path graphquery.Path) bool {
	runtimeEntry := ""
	routeBound := false
	for _, edge := range path.Edges {
		if edge == nil {
			continue
		}
		if edge.Kind == basetypes.EdgeRouteToHandler {
			binding, ok := basetypes.FrameworkBindingFromMeta(edge.Meta)
			if ok && binding.Valid() && binding.SourceContractID == routeID && binding.RuntimeEntryID == edge.To {
				runtimeEntry = binding.TargetCallableID
				routeBound = true
			}
			continue
		}
		if edge.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		fact := basetypes.DataflowFactFromEdge(edge)
		if !graphquery.IsRequestBindingCategory(fact.SemanticCategory) || !fact.HasReturnIndex || !dataflowEdgeHasCallSite(fact) {
			continue
		}
		if routeBound && runtimeEntry != "" && fact.CallerCallable == runtimeEntry {
			return true
		}
	}
	return false
}

func pathHasBoundTarget(req toolscontract.FlowPathRequest, path graphquery.Path) bool {
	if len(path.Nodes) == 0 || len(path.Edges) == 0 {
		return false
	}
	target := path.Nodes[len(path.Nodes)-1]
	allowed, constrained := req.TargetArgIndexes[target]
	if !constrained || len(allowed) == 0 {
		return false
	}
	edge := path.Edges[len(path.Edges)-1]
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.To != target {
		return false
	}
	fact := basetypes.DataflowFactFromEdge(edge)
	return fact.HasArgIndex && containsIndex(allowed, fact.ArgIndex) && dataflowEdgeHasCallSite(fact)
}

func dataflowEdgeHasCallSite(fact basetypes.DataflowFact) bool {
	return fact.CallSiteID != "" || (fact.SourceFile != "" && fact.Line > 0)
}

func containsIndex(values []int, expected int) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func scopeRelevantIDs(prefix []string, boundary *basetypes.Edge) []string {
	result := append([]string(nil), prefix...)
	if boundary != nil {
		if boundary.From != "" {
			result = append(result, boundary.From)
		}
		if boundary.To != "" && !basetypes.IsUnresolvedTarget(boundary.To) {
			result = append(result, boundary.To)
		}
	}
	return result
}

func gapScopeIDs(gap flowresult.Gap) []string {
	values := append([]string{gap.From, gap.BreakpointNodeID, gap.TargetNodeID}, gap.PrefixNodeIDs...)
	if gap.To != "" && !basetypes.IsUnresolvedTarget(gap.To) {
		values = append(values, gap.To)
	}
	result := values[:0]
	for _, value := range values {
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

func projectBudget(value querypolicy.Budget) toolscontract.FlowQueryBudget {
	return toolscontract.FlowQueryBudget{MaxNodes: value.MaxNodes, MaxEdges: value.MaxEdges, MaxDepth: value.MaxDepth, MaxPaths: value.MaxPaths, MaxStates: value.MaxStates, MaxFanout: value.MaxFanout, MaxCandidates: value.MaxCandidates, MaxNodeOccurrences: value.MaxNodeOccurrences}
}

func projectStats(value graphquery.QueryStats) toolscontract.FlowQueryStats {
	return toolscontract.FlowQueryStats{VisitedStates: value.VisitedStates, TraversedEdges: value.TraversedEdges, ExpandedEdgeKinds: value.ExpandedEdgeKinds, MaxFanout: value.MaxFanout, UnresolvedEdges: value.UnresolvedEdges, ProjectionEdges: value.ProjectionEdges, ProjectionInputs: value.ProjectionInputs, CandidateBranches: value.CandidateBranches, ReadEdges: value.ReadEdges, EvaluatedEdges: value.EvaluatedEdges, MaterializedEdges: value.MaterializedEdges}
}

func stableEvidenceID(parts ...string) string {
	hash := contenthash.New()
	for _, part := range parts {
		_, _ = hash.Write([]byte(strconv.Itoa(len(part))))
		_, _ = hash.Write([]byte{':'})
		_, _ = hash.Write([]byte(part))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// edgeInfoIdentity preserves complete projected evidence for IDs and graph materialization.
func edgeInfoIdentity(edges []toolscontract.EdgeInfo) (string, error) {
	return (&flowIdentityCache{}).sequence(edges)
}

type flowIdentityCache struct {
	entries toolscontract.EvidenceIdentityCache
}

// cache owns edge identities for the lifetime of the immutable projection.
func (c *flowIdentityCache) cache() toolscontract.EvidenceIdentityCache {
	if c.entries == nil {
		c.entries = make(toolscontract.EvidenceIdentityCache)
	}
	return c.entries
}

// sequence reuses complete DTO identities within one immutable projection.
func (c *flowIdentityCache) sequence(edges []toolscontract.EdgeInfo) (string, error) {
	entries := c.cache()
	parts := make([]string, 0, len(edges))
	for index := range edges {
		identity, err := entries.EdgeID(&edges[index])
		if err != nil {
			return "", err
		}
		parts = append(parts, identity)
	}
	return edgeidentity.Sequence(parts...), nil
}

// edgeInfo uses the same canonical projection as structured graph reads.
func edgeInfo(edge *basetypes.Edge) toolscontract.EdgeInfo {
	return queryprojection.EdgeInfoFromEdge(edge)
}

func boundaryRef(edge *basetypes.Edge) toolscontract.EdgeRef {
	if edge == nil {
		return toolscontract.EdgeRef{}
	}
	argCount := ""
	if edge.ArgCount != nil {
		argCount = edge.ArgCount.String()
	}
	return toolscontract.EdgeRef{From: edge.From, To: edge.To, Kind: edge.Kind, FilePath: edge.SourceFile, Line: edge.Line, SourceCol: edge.SourceCol, ArgCount: argCount, Alias: edge.Alias}
}

func gapInfo(gap flowresult.Gap) toolscontract.Gap {
	result := toolscontract.Gap{Diagnostic: gap.Diagnostic, Code: gap.Code, Scope: gap.Scope, From: gap.From, To: gap.To, BreakpointNodeID: gap.BreakpointNodeID, PrefixNodeIDs: append([]string(nil), gap.PrefixNodeIDs...), TargetNodeID: gap.TargetNodeID, Kind: gap.Kind, Origin: gap.Origin, Vias: append([]string(nil), gap.Vias...), CandidateNodeIDs: append([]string(nil), gap.CandidateNodeIDs...), CandidateEvidence: append([]basetypes.CandidateEvidence(nil), gap.CandidateEvidence...), Confidence: gap.Confidence, Truncated: gap.Truncated, LowerBound: cloneInt(gap.LowerBound)}
	result.Nature = analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated)
	for _, edge := range gap.EvidenceEdges {
		result.EvidenceEdges = append(result.EvidenceEdges, edgeInfo(edge))
	}
	if gap.BoundaryEdge != nil {
		boundary := edgeInfo(gap.BoundaryEdge)
		result.BoundaryEdge = &boundary
	}
	return result
}

func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func edgeDescription(kind basetypes.EdgeKind) string {
	switch kind {
	case basetypes.EdgeCalls:
		return "caller invokes callee"
	case basetypes.EdgeArgOf:
		return "call-site argument flows to callee parameter"
	case basetypes.EdgeReturnsTo:
		return "called function returns value to caller variable"
	case basetypes.EdgeValueFlow:
		return "value flows from producer to consumer within same scope"
	case basetypes.EdgeFrameworkEntry:
		return "framework runtime invokes entry point"
	default:
		return string(kind)
	}
}
