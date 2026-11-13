package flowhttp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// assertConsumerPairParity compares complete evidence on the same native snapshot.
// The adapters intentionally receive identical normalized options: application defaults may differ.
func assertConsumerPairParity(t *testing.T, state *workspace.State, request toolscontract.FlowPathRequest) toolscontract.FlowPathResult {
	t.Helper()
	owner := testConnection(state).Index.Queries
	portable := pathmatch.PairRequest{
		Rule: consumerFlowRule(request.Profile), Sources: consumerEndpoints(request.SourceIDs),
		Sinks: consumerEndpoints(request.TargetIDs), Options: request.FlowQueryOptions,
	}
	var baseline toolscontract.FlowPathResult
	require.NoError(t, owner.WithService(t.Context(), func(service *codequery.Service) error {
		identity, err := service.SnapshotIdentity(t.Context())
		if err != nil {
			return err
		}
		portable.Options.ExpectedSnapshotIdentity = identity
		request, err = pathmatch.CompilePair(portable)
		if err != nil {
			return err
		}
		baseline, err = service.QueryFlowPaths(t.Context(), request)
		return err
	}))
	var matched pathmatch.PairResult
	require.NoError(t, owner.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		matched, err = pathmatch.QueryPair(t.Context(), service, portable)
		return err
	}))
	require.Equal(t, baseline, matched.FlowPathResult, "Rule changed native evidence or effective budget")
	web, err := queryFlowPairWithUpgrade(t.Context(), state, request)
	require.NoError(t, err)
	require.Equal(t, baseline.FlowEvidence, web.Evidence.Native, "WebUI changed native evidence")
	require.Equal(t, baseline.Pairs, consumerPairOutcomes(web.Pairs))
	assertConsumerEvidenceReferences(t, baseline.FlowEvidence)
	encoded, err := json.Marshal(web)
	require.NoError(t, err)
	var payload struct {
		Evidence map[string]json.RawMessage   `json:"evidence"`
		Pairs    []map[string]json.RawMessage `json:"pairs"`
	}
	require.NoError(t, json.Unmarshal(encoded, &payload))
	require.NotContains(t, payload.Evidence, "Native")
	require.NotContains(t, payload.Evidence, "native")
	for _, pair := range payload.Pairs {
		require.NotContains(t, pair, "paths", "pair outcomes must reference shared evidence")
		require.NotContains(t, pair, "gaps")
	}
	return baseline
}

// assertConsumerNeighborhoodParity checks forward and reverse root attribution, not just path counts.
func assertConsumerNeighborhoodParity(t *testing.T, state *workspace.State, request toolscontract.FlowNeighborhoodRequest) {
	t.Helper()
	owner := testConnection(state).Index.Queries
	portable := pathmatch.NeighborhoodRequest{Rule: consumerFlowRule(request.Profile),
		Endpoints: consumerEndpoints(request.RootIDs), SourceSide: request.Direction == toolscontract.FlowDirectionForward,
		Options: request.FlowQueryOptions}
	var baseline toolscontract.FlowNeighborhoodResult
	require.NoError(t, owner.WithService(t.Context(), func(service *codequery.Service) error {
		identity, err := service.SnapshotIdentity(t.Context())
		if err != nil {
			return err
		}
		portable.Options.ExpectedSnapshotIdentity = identity
		request, err = pathmatch.CompileNeighborhood(portable)
		if err != nil {
			return err
		}
		baseline, err = service.QueryFlowNeighborhood(t.Context(), request)
		return err
	}))
	require.NoError(t, owner.WithService(t.Context(), func(service *codequery.Service) error {
		matched, err := pathmatch.QueryNeighborhood(t.Context(), service, portable)
		require.Equal(t, baseline, matched.FlowNeighborhoodResult)
		return err
	}))
	web, err := queryFlowNeighborhoodWithUpgrade(t.Context(), state, request)
	require.NoError(t, err)
	require.Equal(t, baseline.FlowEvidence, web.Evidence.Native)
	require.Equal(t, baseline.Roots, web.Roots)
	assertConsumerEvidenceReferences(t, baseline.FlowEvidence)
}

// consumerFlowRule selects only the portable profile; it does not change query policy.
func consumerFlowRule(profile basetypes.FlowProfile) *rule.Rule {
	mode := rule.ModeCF
	if profile == basetypes.FlowTaint {
		mode = rule.ModeTF
	}
	return &rule.Rule{Name: "consumer-parity", Mode: mode}
}

// consumerEndpoints retains the requested canonical identities and their order.
func consumerEndpoints(ids []string) []pathmatch.Endpoint {
	result := make([]pathmatch.Endpoint, 0, len(ids))
	for _, id := range ids {
		result = append(result, pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{ID: id}})
	}
	return result
}

// consumerPairOutcomes removes only HTTP-specific presentation fields.
func consumerPairOutcomes(pairs []flowPairView) []toolscontract.FlowPairResult {
	var result []toolscontract.FlowPairResult
	for _, pair := range pairs {
		result = append(result, toolscontract.FlowPairResult{SourceID: pair.SourceID, TargetID: pair.TargetID,
			State: pair.State, PathIDs: pair.PathIDs, GapIDs: pair.GapIDs, BoundaryIDs: pair.BoundaryIDs})
	}
	return result
}

// assertConsumerEvidenceReferences rejects duplicate path payloads and dangling node references.
func assertConsumerEvidenceReferences(t *testing.T, evidence toolscontract.FlowEvidence) {
	t.Helper()
	nodes := make(map[string]bool, len(evidence.Nodes))
	for _, node := range evidence.Nodes {
		require.False(t, nodes[node.ID], "duplicate node payload: %s", node.ID)
		nodes[node.ID] = true
	}
	paths := make(map[string]bool, len(evidence.Paths))
	for _, path := range evidence.Paths {
		require.NotEmpty(t, path.ID)
		require.False(t, paths[path.ID], "duplicate path payload: %s", path.ID)
		paths[path.ID] = true
		for _, id := range path.NodeIDs {
			require.True(t, nodes[id], "path references absent node: %s", id)
		}
	}
}
