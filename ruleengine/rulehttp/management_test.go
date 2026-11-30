package rulehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/ruleengine/builtin"
	"github.com/winezer0/codeindex/ruleengine/catalog"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// testTransport provides strict HTTP decoding without importing either application.
func testTransport() Transport {
	write := func(w http.ResponseWriter, status int, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(value)
	}
	return Transport{JSON: write, Error: func(w http.ResponseWriter, status int, err error) {
		write(w, status, map[string]string{"error": err.Error()})
	}, Decode: func(w http.ResponseWriter, r *http.Request, value any) error {
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		return decoder.Decode(value)
	}}
}

// TestSharedManagementHTTP exercises the published routes against real catalog storage.
func TestSharedManagementHTTP(t *testing.T) {
	root := t.TempDir()
	settings := scanconfig.RuleConfig{UserDir: filepath.Join(root, "rules")}
	source := catalog.New(settings)
	mux := http.NewServeMux()
	owner := Register(mux, source, testTransport())
	defer owner.Shutdown(t.Context())
	request := func(method, path string, value any, want int) *httptest.ResponseRecorder {
		t.Helper()
		body := ""
		if value != nil {
			encoded, err := json.Marshal(value)
			require.NoError(t, err)
			body = string(encoded)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		require.Equal(t, want, response.Code, response.Body.String())
		return response
	}
	defaults, err := builtin.List()
	require.NoError(t, err)
	current := defaults[0]
	response := request(http.MethodGet, "/api/security/rules", nil, http.StatusOK)
	require.Contains(t, response.Body.String(), `"origin":"builtin"`)
	require.Contains(t, response.Body.String(), `"builtin_enabled":true`)
	require.Contains(t, response.Body.String(), `"confirmation_kind":`)
	require.NotContains(t, response.Body.String(), `"verify":`)
	current.Rule.Description = "replacement"
	request(http.MethodPut, "/api/security/rules/"+current.Rule.ID, saveRuleRequest{Rule: current.Rule, Revision: current.Revision}, http.StatusOK)
	entries, err := source.List()
	require.NoError(t, err)
	require.Equal(t, "user", entries[0].Origin)
	require.True(t, entries[0].Overridden)
	require.Equal(t, "replacement", entries[0].Rule.Description)
	original := request(http.MethodGet, "/api/security/builtin-rules/"+current.Rule.ID, nil, http.StatusOK)
	require.NotContains(t, original.Body.String(), `"description":"replacement"`)
	request(http.MethodPut, "/api/security/rules/"+current.Rule.ID, saveRuleRequest{Rule: current.Rule, Revision: "stale"}, http.StatusConflict)
	request(http.MethodDelete, "/api/security/rules/"+current.Rule.ID+"?revision="+entries[0].Revision, nil, http.StatusOK)
	request(http.MethodDelete, "/api/security/rules/"+current.Rule.ID+"?revision="+current.Revision, nil, http.StatusConflict)
	policy, err := source.Policy()
	require.NoError(t, err)
	policy.BuiltinEnabled = false
	request(http.MethodPut, "/api/security/rule-policy", policy, http.StatusOK)
	policyResponse := request(http.MethodGet, "/api/security/rule-policy", nil, http.StatusOK)
	require.Contains(t, policyResponse.Body.String(), `"builtin_enabled":false`)
	current.Rule.ID = "custom-id"
	request(http.MethodPost, "/api/security/rules", saveRuleRequest{Rule: current.Rule}, http.StatusOK)
	loaded, err := source.Load()
	require.NoError(t, err)
	require.Equal(t, "custom-id", loaded.Rules[0].ID)
	require.Len(t, loaded.Rules, 1)
}

// TestRuleHTTPLegacyConfirmation rejects old requests before persisting a definition.
func TestRuleHTTPLegacyConfirmation(t *testing.T) {
	source := catalog.New(scanconfig.RuleConfig{UserDir: t.TempDir()})
	mux := http.NewServeMux()
	owner := Register(mux, source, testTransport())
	defer owner.Shutdown(t.Context())
	for _, fields := range []string{`"verify":"data"`, `"verify":null`, `"confirmation_kind":"state","verify":"data"`} {
		t.Run(fields, func(t *testing.T) {
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/security/rules", strings.NewReader(`{"rule":{`+fields+`}}`)))
			require.Equal(t, http.StatusBadRequest, response.Code)
			require.JSONEq(t, `{"error":"rule: field verify has been removed; use confirmation_kind instead"}`, response.Body.String())
		})
	}
}
