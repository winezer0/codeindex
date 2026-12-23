package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/ruleengine/catalog"
	"github.com/winezer0/codeindex/ruleengine/engine"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// TestRuleWorkbenchUsesCurrentIndex verifies catalog-to-HTTP results over a real borrowed index.
func TestRuleWorkbenchUsesCurrentIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real project indexing and rule HTTP integration")
	}
	root := t.TempDir()
	source := filepath.Join(root, "project")
	require.NoError(t, os.MkdirAll(source, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(source, "main.go"), []byte("package main\nvar password = \"secret\"\nfunc isolatedSink() {}\n"), 0600))
	enabled := false
	settings := scanconfig.RuleConfig{BuiltinEnabled: &enabled, UserDir: filepath.Join(root, "rules")}
	current := rule.Rule{ID: "custom-secret", Name: "same name", Description: "find secrets", Severity: rule.SeverityHigh, Category: "custom", Mode: rule.ModeNone, ConfirmationKind: "secret", Locate: rule.LocateCode, Languages: []string{"go"}, Sinks: []string{"secret"}}
	_, err := catalog.New(settings).Save(current, "")
	require.NoError(t, err)
	handler, state, err := newWorkbench(nil, settings)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, handler.(*ruleWorkbenchHandler).rules.Shutdown(context.Background()))
		require.NoError(t, state.Shutdown(context.Background()))
	})
	request := func(body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/security/scan", strings.NewReader(body)))
		return response
	}
	missing := request(`{"rule_ids":["unknown"]}`)
	require.Equal(t, 400, missing.Code)
	require.Contains(t, missing.Body.String(), "unknown or disabled rule ID")
	empty := request(`{"rule_ids":[]}`)
	require.Equal(t, http.StatusBadRequest, empty.Code)
	require.Contains(t, empty.Body.String(), "no executable rules selected")
	unopened := request(`{"rule_ids":["custom-secret"]}`)
	require.Equal(t, http.StatusConflict, unopened.Code)
	require.JSONEq(t, `{"error":"open an indexed project before scanning"}`, unopened.Body.String())
	require.NoError(t, state.Open(t.Context(), source, true, false))
	response := request(`{"rule_ids":["custom-secret"],"path_retention":"semantic_dedup"}`)
	require.Equal(t, 200, response.Code, response.Body.String())
	var payload struct {
		Report struct {
			Metadata struct {
				CompletedAt      string `json:"completed_at"`
				IncludeTestFiles *bool  `json:"include_test_files"`
			} `json:"metadata"`
			Candidates struct {
				Candidates []struct {
					RuleID   string `json:"rule_id"`
					RuleName string `json:"rule_name"`
					Location struct {
						File string `json:"file_path"`
					} `json:"location"`
				}
			} `json:"candidates"`
			Executions []engine.ScanExecutionReport `json:"rule_scan_executions"`
		} `json:"report"`
	}
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &payload))
	completed, err := time.Parse(time.RFC3339Nano, payload.Report.Metadata.CompletedAt)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), completed, time.Minute)
	require.NotNil(t, payload.Report.Metadata.IncludeTestFiles)
	require.False(t, *payload.Report.Metadata.IncludeTestFiles)
	require.Len(t, payload.Report.Candidates.Candidates, 1)
	require.Equal(t, "custom-secret", payload.Report.Candidates.Candidates[0].RuleID)
	require.Equal(t, "same name", payload.Report.Candidates.Candidates[0].RuleName)
	require.Equal(t, "main.go", payload.Report.Candidates.Candidates[0].Location.File)
	require.Equal(t, "custom-secret", payload.Report.Executions[0].Rules[0].RuleID)
	require.Equal(t, engine.ExecutionCompleted, payload.Report.Executions[0].Rules[0].Status)
	require.Contains(t, response.Body.String(), `"origin":"user"`)
	evidence := httptest.NewRecorder()
	handler.ServeHTTP(evidence, httptest.NewRequest(http.MethodGet, "/api/security/evidence/source?file=main.go&line=2&context=1", nil))
	require.Equal(t, http.StatusOK, evidence.Code, evidence.Body.String())
	require.Contains(t, evidence.Body.String(), "secret")
	for _, shape := range []string{"source_only", "sink_only"} {
		t.Run(shape, func(t *testing.T) {
			graphRule := rule.Rule{ID: "root-" + shape, Name: "isolated endpoint", Description: "find isolated function",
				Severity: rule.SeverityInfo, Category: "custom", Mode: rule.ModeCF, ConfirmationKind: "data", Locate: rule.LocateNode, Languages: []string{"go"}}
			if shape == "source_only" {
				graphRule.Sources = []string{"isolatedSink"}
			} else {
				graphRule.Sinks = []string{"isolatedSink"}
			}
			_, err := catalog.New(settings).Save(graphRule, "")
			require.NoError(t, err)
			response := request(`{"rule_ids":["` + graphRule.ID + `"],"path_retention":"semantic_dedup"}`)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var result struct {
				Report struct {
					Candidates struct {
						Candidates []struct {
							RuleID         string `json:"rule_id"`
							Status         string `json:"status"`
							EvidenceStatus string `json:"evidence_status"`
							Evidence       []struct {
								Type      string `json:"type"`
								GraphPath struct {
									IDs   []string `json:"node_ids"`
									Edges []any    `json:"edges"`
								} `json:"graph_path"`
							} `json:"evidence"`
							RawFinding struct {
								RootID string `json:"root_id"`
								Path   []any  `json:"path"`
							} `json:"raw_finding"`
						}
					} `json:"candidates"`
				} `json:"report"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
			require.Len(t, result.Report.Candidates.Candidates, 1, response.Body.String())
			item := result.Report.Candidates.Candidates[0]
			require.Equal(t, graphRule.ID, item.RuleID)
			require.Equal(t, shape, item.Status)
			require.Equal(t, "candidate", item.EvidenceStatus)
			require.Empty(t, item.RawFinding.Path)
			require.NotEmpty(t, item.RawFinding.RootID)
			graphEvidence := 0
			for _, entry := range item.Evidence {
				if entry.Type == "graph_path" {
					graphEvidence++
					require.Equal(t, []string{item.RawFinding.RootID}, entry.GraphPath.IDs)
					require.Empty(t, entry.GraphPath.Edges)
				}
			}
			require.Equal(t, 1, graphEvidence)
		})
	}
}

// TestWorkbenchIgnoresConfigurationFiles verifies a nearby YAML file is never loaded.
func TestWorkbenchIgnoresConfigurationFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	path := filepath.Join(root, "config.yaml")
	contents := []byte("invalid: [YAML\n")
	require.NoError(t, os.WriteFile(path, contents, 0600))
	handler, state, err := newWorkbench(nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, handler.(*ruleWorkbenchHandler).rules.Shutdown(context.Background()))
		require.NoError(t, state.Shutdown(context.Background()))
	})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/security/rule-policy", nil))
	require.Equal(t, http.StatusOK, response.Code)
	var policy scanconfig.Policy
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &policy))
	require.True(t, policy.BuiltinEnabled)
	require.Empty(t, policy.DisabledIDs)
	unchanged, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, contents, unchanged)
}

// TestWorkbenchPolicyIsProcessLocal verifies HTTP updates never rewrite startup configuration.
func TestWorkbenchPolicyIsProcessLocal(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "config.yaml")
	contents := []byte("# This file is unrelated to CodeIndexUI.\nrule:\n  builtin_enabled: false\n")
	require.NoError(t, os.WriteFile(path, contents, 0400))
	newHandler := func() http.Handler {
		t.Helper()
		options, err := parseWorkbenchOptions([]string{"--rules-dir", filepath.Join(root, "rules")})
		require.NoError(t, err)
		handler, state, err := newWorkbench(nil, options.Rule)
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, handler.(*ruleWorkbenchHandler).rules.Shutdown(context.Background()))
			require.NoError(t, state.Shutdown(context.Background()))
		})
		return handler
	}
	request := func(handler http.Handler, method string, input *scanconfig.Policy, want int) scanconfig.Policy {
		t.Helper()
		body := ""
		if input != nil {
			encoded, err := json.Marshal(input)
			require.NoError(t, err)
			body = string(encoded)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, "/api/security/rule-policy", strings.NewReader(body)))
		require.Equal(t, want, response.Code, response.Body.String())
		var result scanconfig.Policy
		if want == http.StatusOK {
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
		}
		return result
	}
	handler := newHandler()
	initial := request(handler, http.MethodGet, nil, http.StatusOK)
	require.True(t, initial.BuiltinEnabled)
	require.Equal(t, []string{}, initial.DisabledIDs)
	input := initial
	input.BuiltinEnabled = false
	input.DisabledIDs = []string{"runtime-disabled"}
	updated := request(handler, http.MethodPut, &input, http.StatusOK)
	require.False(t, updated.BuiltinEnabled)
	require.Equal(t, input.DisabledIDs, updated.DisabledIDs)
	require.NotEqual(t, initial.Revision, updated.Revision)
	require.Equal(t, updated, request(handler, http.MethodGet, nil, http.StatusOK))
	request(handler, http.MethodPut, &input, http.StatusConflict)
	unchanged, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, contents, unchanged)
	files, err := os.ReadDir(root)
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "config.yaml", files[0].Name())
	restarted := request(newHandler(), http.MethodGet, nil, http.StatusOK)
	require.True(t, restarted.BuiltinEnabled)
	require.Equal(t, initial.DisabledIDs, restarted.DisabledIDs)
	require.NotEqual(t, updated.Revision, restarted.Revision)
}
