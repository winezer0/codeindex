package flowhttp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/internal/testfixture"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// TestNativeUnknownAddressGapHTTP verifies compact gap evidence through the real SQLite overlay and HTTP route.
func TestNativeUnknownAddressGapHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native SQLite overlay and HTTP acceptance in short mode")
	}
	for _, language := range []string{"c", "cpp"} {
		t.Run(language, func(t *testing.T) { checkNativeUnknownAddressGapHTTP(t, language) })
	}
}

// checkNativeUnknownAddressGapHTTP verifies compact evidence without recreating removed diagnostic provenance.
func checkNativeUnknownAddressGapHTTP(t *testing.T, language string) {
	t.Helper()
	root := t.TempDir()
	fixtureRoot, err := testfixture.Path(filepath.Join("others", "full-value-flow", "external-http", language))
	require.NoError(t, err)
	fixture := filepath.Join(fixtureRoot, "gaps."+language)
	source, err := os.ReadFile(fixture)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "gaps."+language), source, 0o600))
	preparer, err := graphadapter.NewLocalPreparer()
	require.NoError(t, err)
	prepared, err := preparer.(graphapp.PolicyPreparer).PrepareWithOptions(t.Context(), root, graphapp.PrepareOptions{FullValueFlowEnabled: true})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
	require.True(t, prepared.FullValueFlowEnabled)
	state := newWorkspaceState(workspace.Dependencies{})
	state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
	from := nativeFlowHTTPNode(t, prepared.Queries, "unknownNativeInput")
	to := nativeFlowHTTPNode(t, prepared.Queries, "unknownNativeOut")
	response := productionFlowHTTP(t, state, flowSearchRequest{FromIDs: []string{from.ID}, ToIDs: []string{to.ID}, Depth: 16, MaxPaths: 8, IncludeDataFlow: true})
	var found bool
	for _, gap := range response.diagnosticsFor(basetypes.FlowTaint).GapEvidence {
		found = found || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic == nil && gap.BreakpointNodeID == from.ID
	}
	require.True(t, found, "HTTP response must retain the compact unknown-address gap on the actual source: %+v", response)
	require.True(t, response.diagnosticsFor(basetypes.FlowTaint).CoverageLimited)
	isolated := nativeFlowHTTPNode(t, prepared.Queries, "unknownNativeIsolated")
	response = productionFlowHTTP(t, state, flowSearchRequest{FromIDs: []string{from.ID}, ToIDs: []string{isolated.ID}, Depth: 16, MaxPaths: 8, IncludeDataFlow: true})
	require.Empty(t, response.DataPaths)
	require.Len(t, response.DataPairs, 1)
	require.Equal(t, toolscontract.FlowPairIncomplete, response.DataPairs[0].State)
	assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: []string{from.ID}, TargetIDs: []string{isolated.ID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 16, Limit: 8}})
	var result pathmatch.PairResult
	err = prepared.Queries.WithService(t.Context(), func(service *queryserv.Service) error {
		request := pathmatch.PairRequest{Rule: &rule.Rule{Name: "native-gap", Mode: rule.ModeTF},
			Sources: []pathmatch.Endpoint{{Endpoint: valueendpoint.Endpoint{ID: from.ID}}},
			Sinks:   []pathmatch.Endpoint{{Endpoint: valueendpoint.Endpoint{ID: isolated.ID}}}}
		var queryErr error
		result, queryErr = pathmatch.QueryPair(t.Context(), service, request)
		require.NoError(t, queryErr)
		candidates, materializeErr := pathmatch.MaterializePair(t.Context(), service, pathmatch.PairMaterialization{Request: request, Result: result})
		require.True(t, candidates.Incomplete, "rule search must retain incomplete query: %+v", result)
		return materializeErr
	})
	require.NoError(t, err)
	require.Len(t, result.Pairs, 1)
	require.Equal(t, toolscontract.FlowPairIncomplete, result.Pairs[0].State)
	var ruleGap bool
	for _, gap := range result.Gaps {
		ruleGap = ruleGap || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic == nil && gap.BreakpointNodeID == from.ID
	}
	require.True(t, ruleGap, "rule query must retain the same compact source gap: %+v", result)
}
