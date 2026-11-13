package flowhttp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// TestNativeUnknownAddressGapHTTP verifies source diagnostics through the real SQLite overlay and HTTP route.
func TestNativeUnknownAddressGapHTTP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping native SQLite overlay and HTTP acceptance in short mode")
	}
	for _, language := range []string{"c", "cpp"} {
		t.Run(language, func(t *testing.T) { checkNativeUnknownAddressGapHTTP(t, language) })
	}
}

// checkNativeUnknownAddressGapHTTP loads the native fixture and verifies located gap projection.
func checkNativeUnknownAddressGapHTTP(t *testing.T, language string) {
	t.Helper()
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "..", "..", "..", "vulndemo", "others", "full-value-flow", "external-http", language, "gaps."+language)
	source, err := os.ReadFile(fixture)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "gaps."+language), source, 0o600))
	preparer, err := graphadapter.NewLocalPreparer()
	require.NoError(t, err)
	prepared, err := preparer.Prepare(t.Context(), root, false)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
	owner := nativeFlowHTTPNode(t, prepared.Queries, "unknown_native")
	require.NoError(t, prepared.Enhancement.UpgradeFullValueFlow(t.Context(), []enrichment.FullValueFlowCandidate{{FilePath: owner.FilePath, FunctionID: owner.ID, Language: owner.Language}}))
	state := newWorkspaceState(workspace.Dependencies{})
	state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
	from := nativeFlowHTTPNode(t, prepared.Queries, "unknownNativeInput")
	to := nativeFlowHTTPNode(t, prepared.Queries, "unknownNativeOut")
	response := productionFlowHTTP(t, state, flowSearchRequest{FromIDs: []string{from.ID}, ToIDs: []string{to.ID}, Depth: 16, MaxPaths: 8, IncludeDataFlow: true})
	var found bool
	for _, gap := range response.diagnosticsFor(basetypes.FlowTaint).GapEvidence {
		found = found || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic != nil && gap.Diagnostic.Line > 0 && gap.Diagnostic.Column > 0
	}
	require.True(t, found, "HTTP response must retain the located unknown-address diagnostic: %+v", response)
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
		ruleGap = ruleGap || gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic != nil && gap.Diagnostic.Line > 0 && gap.Diagnostic.Column > 0
	}
	require.True(t, ruleGap, "rule query must retain the located diagnostic: %+v", result)
}
