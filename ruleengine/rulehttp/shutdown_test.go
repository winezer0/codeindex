package rulehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/rulecheck"
	"github.com/winezer0/codeindex/ruleengine/rulecheck/batch"
)

type batchCatalog struct{}

// Load implements the catalog contract without external fixtures.
func (batchCatalog) Load() (*rule.RuleSet, error) { return &rule.RuleSet{}, nil }

// List returns one saved rule revision with an executable fixture marker.
func (batchCatalog) List() ([]rule.CatalogEntry, error) {
	return []rule.CatalogEntry{{Rule: rule.Rule{ID: "one", TestCases: []rule.RuleTestCase{{Name: "one"}}}, Revision: "rev"}}, nil
}

// TestRegisteredLifecycleShutdownDrainsBatchAndRejectsRestart verifies shutdown through registered routes.
func TestRegisteredLifecycleShutdownDrainsBatchAndRejectsRestart(t *testing.T) {
	mux := http.NewServeMux()
	owner := Register(mux, batchCatalog{}, testTransport())
	started := make(chan struct{})
	owner.(*handler).batchTests = batch.NewManager(func(ctx context.Context, _ *rule.Rule) (rulecheck.TestReport, error) {
		close(started)
		<-ctx.Done()
		return rulecheck.TestReport{}, ctx.Err()
	})
	response := httptest.NewRecorder()
	const body = `{"rules":[{"id":"one","revision":"rev"}]}`
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/security/rules/batch-tests", strings.NewReader(body)))
	if response.Code != http.StatusAccepted {
		t.Fatalf("start = %d %s", response.Code, response.Body.String())
	}
	var run batch.Run
	if err := json.Unmarshal(response.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := owner.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/security/rules/batch-tests/"+run.ID, nil))
	if response.Code != http.StatusOK {
		t.Fatalf("get = %d %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	if run.State != batch.StatusCanceled || run.Results[0].Status != batch.StatusCanceled {
		t.Fatalf("result = %+v", run)
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/security/rules/batch-tests", strings.NewReader(body)))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("restart = %d %s", response.Code, response.Body.String())
	}
}
