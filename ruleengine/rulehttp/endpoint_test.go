package rulehttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

type readOnlyCatalog struct{ loadErr error }

// Load supplies a deliberately non-writable host for capability boundary tests.
func (c readOnlyCatalog) Load() (*rule.RuleSet, error) { return &rule.RuleSet{}, c.loadErr }

// TestUnavailableCapabilities verifies read-only hosts cannot mutate files or source policy.
func TestUnavailableCapabilities(t *testing.T) {
	for _, test := range []struct{ method, path string }{
		{http.MethodGet, "/api/security/rules/one"},
		{http.MethodPost, "/api/security/rules"},
		{http.MethodPut, "/api/security/rules/one"},
		{http.MethodDelete, "/api/security/rules/one"},
		{http.MethodGet, "/api/security/rule-policy"},
		{http.MethodPost, "/api/security/rules/batch-tests"},
	} {
		t.Run(test.method+test.path, func(t *testing.T) {
			mux := http.NewServeMux()
			owner := Register(mux, readOnlyCatalog{}, testTransport())
			defer owner.Shutdown(context.Background())
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(test.method, test.path, strings.NewReader(`{}`)))
			require.Equal(t, http.StatusServiceUnavailable, response.Code, response.Body.String())
		})
	}
	for _, source := range []Catalog{nil, readOnlyCatalog{}, readOnlyCatalog{loadErr: errors.New("unreadable")}} {
		mux := http.NewServeMux()
		owner := Register(mux, source, testTransport())
		defer owner.Shutdown(context.Background())
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/security/rules", nil))
		switch {
		case source == nil:
			require.Equal(t, 503, response.Code)
		case source.(readOnlyCatalog).loadErr != nil:
			require.Equal(t, 500, response.Code)
		default:
			require.Equal(t, 200, response.Code)
		}
	}
}

// TestManagementRequestBoundaries covers malformed inputs, immutable originals and missing batch identities.
func TestManagementRequestBoundaries(t *testing.T) {
	mux := http.NewServeMux()
	source := rule.NewFileCatalog(t.TempDir())
	owner := Register(mux, source, testTransport())
	defer owner.Shutdown(context.Background())
	current := rule.Rule{ID: "one", Name: "One", Description: "Secret marker", Severity: rule.SeverityHigh, Category: "custom", Mode: rule.ModeNone, ConfirmationKind: "secret", Locate: rule.LocateCode, Sinks: []string{"secret"}, TestCases: []rule.RuleTestCase{{Name: "match", Expect: "match", Files: []rule.RuleTestFile{{Path: "sample.txt", Content: "secret"}}}}}
	entry, err := source.Save(current, "")
	require.NoError(t, err)
	request := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
		require.Equal(t, want, response.Code, response.Body.String())
		return response
	}
	for _, test := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, "/api/security/rules/one", "", 200},
		{http.MethodGet, "/api/security/rules/missing", "", 404},
		{http.MethodGet, "/api/security/builtin-rules/missing", "", 404},
		{http.MethodPost, "/api/security/rules", `{`, 400},
		{http.MethodPut, "/api/security/rules/one", `{`, 400},
		{http.MethodPost, "/api/security/rules/test-cases", `{`, 400},
		{http.MethodPost, "/api/security/rules/batch-tests", `{`, 400},
		{http.MethodPost, "/api/security/rules", `{"revision":"stale"}`, 400},
		{http.MethodPut, "/api/security/rules/one", `{"rule":{"id":"two"}}`, 400},
		{http.MethodPut, "/api/security/rules/missing", `{"rule":{"id":"missing"}}`, 404},
		{http.MethodGet, "/api/security/rules/batch-tests/missing", "", 404},
		{http.MethodPost, "/api/security/rules/batch-tests/missing/cancel", "", 404},
		{http.MethodPost, "/api/security/rules/test-cases", `{"case_index":0}`, 400},
		{http.MethodPost, "/api/security/rules/test-cases", `{"rule":{}}`, 400},
	} {
		t.Run(test.method+test.path+test.body, func(t *testing.T) { request(test.method, test.path, test.body, test.status) })
	}
	data, err := json.Marshal(map[string]any{"rule": current, "case_index": 0})
	require.NoError(t, err)
	tested := request(http.MethodPost, "/api/security/rules/test-cases", string(data), 200)
	require.Contains(t, tested.Body.String(), `"passed":true`)
	data, err = json.Marshal(map[string]any{"rules": []map[string]string{{"id": current.ID, "revision": entry.Revision}}})
	require.NoError(t, err)
	started := request(http.MethodPost, "/api/security/rules/batch-tests", string(data), 202)
	var batch struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(started.Body.Bytes(), &batch))
	require.NotEmpty(t, batch.ID)
	request(http.MethodGet, "/api/security/rules/batch-tests/"+batch.ID, "", 200)
	request(http.MethodPost, "/api/security/rules/batch-tests/"+batch.ID+"/cancel", "", 200)
}
