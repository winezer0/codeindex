package flowhttp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graphquery"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// TestWebFlowProductionUpgrade uses the production preparer, resolver and overlay producer.
// This core lifecycle regression remains enabled in short mode.
func TestWebFlowProductionUpgrade(t *testing.T) {
	fixtureRoot := os.Getenv("MGSAST_TEST_VULNDEMO_ROOT")
	if fixtureRoot == "" {
		fixtureRoot = filepath.Join("..", "..", "..", "..", "..", "vulndemo")
	}
	for _, mode := range []string{"pair", "neighborhood", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"main.go", "go.mod"} {
				data, err := os.ReadFile(filepath.Join(fixtureRoot, "others", "flow-closure", name))
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0o600))
			}
			preparer, err := graphadapter.NewLocalPreparer()
			require.NoError(t, err)
			prepared, err := preparer.(graphapp.PolicyPreparer).PrepareWithOptions(t.Context(), root, graphapp.PrepareOptions{ValueFlowBudget: enrichment.FullValueFlowBudget{Enabled: mode != "disabled"}})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
			source := upgradeFixtureNode(t, prepared.Queries, "Source")
			sink := upgradeFixtureNode(t, prepared.Queries, "Sink")
			state := newWorkspaceState(workspace.Dependencies{})
			state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
			input := flowSearchRequest{FromIDs: []string{source}, ToIDs: []string{sink}, Depth: 12, MaxPaths: 8, IncludeDataFlow: true,
				SourceReturnIndexes: map[string][]int{source: {0}}, TargetArgIndexes: map[string][]int{sink: {1}}}
			if mode == "neighborhood" {
				input.ToIDs, input.SourceReturnIndexes, input.TargetArgIndexes = nil, nil, nil
				// An empty call neighborhood must not trigger value-flow expansion.
				input.IncludeCallFlow, input.IncludeDataFlow = true, false
			}
			before := assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{sink},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 12, Limit: 8,
					SourceReturnIndexes: map[string][]int{source: {0}}, TargetArgIndexes: map[string][]int{sink: {1}}}})
			published := productionFlowHTTP(t, state, input)
			if mode == "neighborhood" || mode == "disabled" {
				profile := basetypes.FlowCall
				if mode == "disabled" {
					profile = basetypes.FlowTaint
				}
				require.Empty(t, published.diagnosticsFor(profile).UpgradeStatuses)
				after := assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{sink},
					FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 12, Limit: 8,
						SourceReturnIndexes: map[string][]int{source: {0}}, TargetArgIndexes: map[string][]int{sink: {1}}}})
				require.Equal(t, before.SnapshotIdentity, after.SnapshotIdentity)
				require.Empty(t, prepared.Enhancement.FullValueFlowUpgradeStatusSnapshot())
				return
			}
			require.NotEmpty(t, published.diagnosticsFor(basetypes.FlowTaint).UpgradeStatuses)
			// A subsequent call query must not inherit the previous taint upgrade report.
			callResult, callErr := queryFlowNeighborhoodWithUpgrade(t.Context(), state, toolscontract.FlowNeighborhoodRequest{
				RootIDs: []string{source}, Direction: toolscontract.FlowDirectionForward,
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 24},
			})
			require.NoError(t, callErr)
			require.Empty(t, callResult.Evidence.UpgradeStatuses)
			after := assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{sink},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 12, Limit: 8,
					SourceReturnIndexes: map[string][]int{source: {0}}, TargetArgIndexes: map[string][]int{sink: {1}}}})
			require.NotEqual(t, before.SnapshotIdentity, after.SnapshotIdentity)
			_, staleErr := queryFlowPairWithUpgrade(t.Context(), state, toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{sink},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, ExpectedSnapshotIdentity: before.SnapshotIdentity}})
			require.ErrorIs(t, staleErr, toolscontract.ErrRevisionMismatch)
			options := toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 12, Limit: 8, ScanBudget: 2000, MaxStates: 5000, IncludePotentialCandidates: true, IncludeDynamicCandidates: true}
			var evidence flowEvidenceView
			if mode == "pair" {
				options.SourceReturnIndexes, options.TargetArgIndexes = map[string][]int{source: {0}}, map[string][]int{sink: {1}}
				result, err := queryFlowPairWithUpgrade(t.Context(), state, toolscontract.FlowPathRequest{
					SourceIDs: []string{source}, TargetIDs: []string{sink}, FlowQueryOptions: options,
				})
				require.NoError(t, err)
				evidence = result.Evidence
			} else {
				result, err := queryFlowNeighborhoodWithUpgrade(t.Context(), state, toolscontract.FlowNeighborhoodRequest{
					RootIDs: []string{source}, Direction: toolscontract.FlowDirectionForward, FlowQueryOptions: options,
				})
				require.NoError(t, err)
				evidence = result.Evidence
			}
			statuses := prepared.Enhancement
			require.NotNil(t, statuses)
			snapshot := statuses.FullValueFlowUpgradeStatusSnapshot()
			require.NotEmpty(t, snapshot)
			for _, status := range evidence.UpgradeStatuses {
				require.Contains(t, snapshot, status)
			}
			for _, status := range snapshot {
				require.Equal(t, enrichment.FullValueFlowUpgradeStateUpgraded, status.State)
			}
			// Expansion completion is independent of a verified taint proof.
			// The local fixture still lacks memory binding; preserve that gap.
			for _, path := range evidence.Paths {
				require.NotEqual(t, basetypes.ValueProofVerified, path.Classification)
			}
			if mode == "pair" {
				require.NotEmpty(t, evidence.Gaps)
			}
			require.NoError(t, prepared.Queries.WithService(t.Context(), func(service *codequery.Service) error {
				revision, err := service.AnalysisRevision(t.Context())
				if err != nil {
					return err
				}
				edges, err := httpfixture.Edges(t.Context(), service, toolscontract.EdgeCatalogRequest{})
				if err != nil {
					return err
				}
				var enriched []toolscontract.EdgeInfo
				for _, edge := range edges {
					if edge.FactOrigin == graphquery.FactOriginEnriched {
						enriched = append(enriched, edge)
						require.Equal(t, revision.CacheKey(), edge.AnalysisRevision)
					}
				}
				require.NotEmpty(t, enriched)
				require.Equal(t, revision.CacheKey(), evidence.Revision)
				return nil
			}))
		})
	}
}

// productionFlowHTTP exercises the actual route, query entry and response projection.
func productionFlowHTTP(t *testing.T, state *workspace.State, input flowSearchRequest) SearchResponse {
	t.Helper()
	body, err := json.Marshal(input)
	require.NoError(t, err)
	mux := http.NewServeMux()
	(&handler{state: state}).registerTestRoutes(mux)
	response := httpfixture.Serve(mux, http.MethodPost, "/api/codegraph/flow/search", string(body))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var result SearchResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	return result
}

// upgradeFixtureNode resolves a parser-owned callable from the production session.
func upgradeFixtureNode(t *testing.T, owner *codequery.Session, name string) string {
	t.Helper()
	var nodes []toolscontract.NodeInfo
	err := owner.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		nodes, _, err = httpfixture.Nodes(t.Context(), service, toolscontract.NodeCatalogRequest{Text: name}, 30)
		return err
	})
	require.NoError(t, err)
	for _, node := range nodes {
		if node.Name == name {
			return node.ID
		}
	}
	t.Fatalf("callable %s missing", name)
	return ""
}
