package flowhttp

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestHTTPRecursiveRetentionKeepsIncomplete exercises all exposed policies over a real SQLite query.
// This small deterministic regression is required in short mode as well.
func TestHTTPRecursiveRetentionKeepsIncomplete(t *testing.T) {
	root, err := testfixture.Path("others/recursive-flow")
	require.NoError(t, err)
	provider := httpfixture.NewIndexedWebProvider(t, root, "recursive.sqlite")
	handler := testHandlerWithRoot(t, provider, root)
	ids := make(map[string]string)
	for _, name := range []string{"DirectEntry", "Sink", "Unreachable"} {
		nodes, err := provider.FindNodesByNameContext(t.Context(), name)
		require.NoError(t, err)
		for _, node := range nodes {
			if node.Name == name {
				ids[name] = node.ID
			}
		}
		require.NotEmpty(t, ids[name])
	}
	var original *SearchResponse
	for _, policy := range []string{flowPathRetentionSemanticDedup, flowPathRetentionHighestConfidence, flowPathRetentionCoveredPathDedup, flowPathRetentionNodeEdgeDedup} {
		t.Run(policy, func(t *testing.T) {
			body, err := json.Marshal(flowSearchRequest{FromIDs: []string{ids["DirectEntry"]}, ToIDs: []string{ids["Sink"], ids["Unreachable"]},
				Depth: 32, MaxPaths: 100, IncludeCallFlow: true, PathRetention: policy})
			require.NoError(t, err)
			response := httpfixture.Serve(handler, http.MethodPost, "/api/codegraph/flow/search", string(body))
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var result SearchResponse
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
			require.True(t, result.Truncation.Truncated)
			require.Contains(t, result.Truncation.Reasons, graphquery.TruncationMaxNodeOccurrences)
			wantCount := 2
			if policy == flowPathRetentionHighestConfidence {
				wantCount = 1
			}
			require.Len(t, result.Paths, wantCount)
			foundIncomplete := false
			for _, pair := range result.Pairs {
				if pair.TargetID == ids["Unreachable"] {
					require.Equal(t, toolscontract.FlowPairIncomplete, pair.State)
					foundIncomplete = true
				}
			}
			require.True(t, foundIncomplete)
			if original == nil {
				original = &result
				return
			}
			require.Equal(t, original.Truncation, result.Truncation)
			require.Equal(t, original.Diagnostics, result.Diagnostics)
			require.Equal(t, original.Pairs, result.Pairs)
		})
	}
}
