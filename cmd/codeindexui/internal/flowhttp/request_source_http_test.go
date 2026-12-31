package flowhttp

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/parser/basetypes"
)

// TestHTTPRequestSourceAccessKeepsEntryContextComplete exercises real semantic field reads.
func TestHTTPRequestSourceAccessKeepsEntryContextComplete(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real easy/go semantic indexing and HTTP integration in short mode")
	}
	root, err := testfixture.Path("easy/go")
	require.NoError(t, err)
	config := indexer.DefaultConfig()
	config.EnableLSP, config.EnableSCIP = false, false
	config.EnableSemanticPhase = true
	provider := httpfixture.NewIndexedWebProviderWithConfig(t, root, "request-source.sqlite", config)
	handler := testHandlerWithRoot(t, provider, root)
	commandID := easyGoCommandID(t, provider)
	result := querySinkSearch(t, handler, "Command", []string{commandID})
	require.Len(t, result.Paths, 2)
	require.NotEmpty(t, result.DataPaths)
	var accesses []flowEvidenceGap
	for _, gap := range result.diagnosticsFor(basetypes.FlowTaint).GapEvidence {
		if gap.Code == analysiscontract.GapAccessValueFlowUnproven && gap.BoundaryEdge != nil && gap.BoundaryEdge.FilePath == "main.go" {
			accesses = append(accesses, gap)
			source, err := provider.GetNodeContext(t.Context(), gap.BoundaryEdge.From)
			require.NoError(t, err)
			require.NotNil(t, source)
			require.Equal(t, "net/http.Request.URL", source.QualName)
			require.Contains(t, []int{13, 14}, gap.BoundaryEdge.Line)
			require.Equal(t, analysiscontract.DiagnosticFiltered, gap.Nature)
		}
	}
	require.NotEmpty(t, accesses, "semantic Request.URL access must be present in the regression")
	require.NotContains(t, result.diagnosticsFor(basetypes.FlowTaint).Gaps, analysiscontract.GapAccessValueFlowUnproven)
	require.False(t, result.diagnosticsFor(basetypes.FlowTaint).CoverageLimited)
	require.False(t, result.diagnosticsFor(basetypes.FlowTaint).Truncation.Truncated)
	body, err := json.Marshal(map[string]any{"to_ids": []string{commandID}, "depth": 48, "max_paths": 100,
		"include_call_flow": false, "include_data_flow": true, "result_dedup": "conservative"})
	require.NoError(t, err)
	response := httpfixture.Serve(handler, http.MethodPost, "/api/codegraph/flow/search", string(body))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var dataOnly SearchResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &dataOnly))
	require.Empty(t, dataOnly.Paths)
	require.Equal(t, result.DataPaths, dataOnly.DataPaths)
	require.Equal(t, result.diagnosticsFor(basetypes.FlowTaint).GapEvidence, dataOnly.diagnosticsFor(basetypes.FlowTaint).GapEvidence)
	require.False(t, dataOnly.diagnosticsFor(basetypes.FlowTaint).CoverageLimited)
	require.False(t, dataOnly.diagnosticsFor(basetypes.FlowTaint).Truncation.Truncated)
}
