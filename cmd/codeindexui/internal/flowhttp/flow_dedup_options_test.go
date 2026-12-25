package flowhttp

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"net/http/httptest"
	"testing"
)

// TestFlowDedupRequestPlans preserves custom order, explicit empty and omitted defaults across HTTP verbs.
func TestFlowDedupRequestPlans(t *testing.T) {
	for _, tc := range []struct {
		name, body, url string
		want            chaindedup.Options
	}{
		{"default", `{}`, "/", chaindedup.Options{Scheme: chaindedup.QueryBalanced}},
		{"preset", `{"result_dedup":"aggressive"}`, "/?result_dedup=aggressive", chaindedup.Options{Scheme: chaindedup.QueryAggressive}},
		{"ordered", `{"result_dedup_steps":["covered","exact","covered"]}`, "/?result_dedup_steps=%5B%22covered%22,%22exact%22,%22covered%22%5D", chaindedup.Options{Steps: []chaindedup.Step{chaindedup.StepCovered, chaindedup.StepExact, chaindedup.StepCovered}}},
		{"empty", `{"result_dedup_steps":[]}`, "/?result_dedup_steps=%5B%5D", chaindedup.Options{Steps: []chaindedup.Step{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var request flowSearchRequest
			require.NoError(t, json.Unmarshal([]byte(tc.body), &request))
			require.NoError(t, request.normalizeFlowSearchRequest())
			require.Equal(t, tc.want, chaindedup.Options{Scheme: request.ResultDedup, Steps: request.ResultDedupSteps})
			get, err := flowDedupFromURL(httptest.NewRequest("GET", tc.url, nil))
			require.NoError(t, err)
			require.Equal(t, tc.want, get)
		})
	}
	for _, body := range []string{`{"path_retention":"semantic_dedup"}`, `{"result_dedup":"semantic_dedup"}`, `{"result_dedup":"balanced","result_dedup_steps":[]}`, `{"result_dedup_steps":["unknown"]}`} {
		var request flowSearchRequest
		err := json.Unmarshal([]byte(body), &request)
		if err == nil {
			err = request.normalizeFlowSearchRequest()
		}
		require.Error(t, err, body)
	}
	for _, url := range []string{"/?path_retention=semantic_dedup", "/?result_dedup=balanced&result_dedup_steps=%5B%5D", "/?result_dedup_steps=invalid"} {
		_, err := flowDedupFromURL(httptest.NewRequest("GET", url, nil))
		require.Error(t, err, url)
	}
}
