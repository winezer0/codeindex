// Package rulehttp serves catalog editing and rule validation independently of project queries.
package rulehttp

import (
	"context"
	"net/http"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/rulecheck/batch"
)

// Lifecycle lets the composition root stop background rule validation.
type Lifecycle interface {
	Shutdown(context.Context) error
}

// Catalog supplies rules; writable capabilities are detected per endpoint.
type Catalog interface{ Load() (*rule.RuleSet, error) }

// Transport supplies the host's response policy and strict request decoder.
type Transport struct {
	JSON   func(http.ResponseWriter, int, any)
	Error  func(http.ResponseWriter, int, error)
	Decode func(http.ResponseWriter, *http.Request, any) error
}
type handler struct {
	catalog    Catalog
	transport  Transport
	batchTests *batch.Manager
}

// Register mounts rule routes using one catalog and one batch manager.
func Register(mux *http.ServeMux, catalog Catalog, transport Transport) Lifecycle {
	s := &handler{catalog: catalog, transport: transport, batchTests: batch.NewManager(nil)}
	mux.HandleFunc("GET /api/security/rule-policy", s.rulePolicy)
	mux.HandleFunc("PUT /api/security/rule-policy", s.rulePolicy)
	mux.HandleFunc("GET /api/security/rules", s.rules)
	mux.HandleFunc("GET /api/security/rules/{id}", s.ruleDetail)
	mux.HandleFunc("GET /api/security/builtin-rules/{id}", s.builtinRule)
	mux.HandleFunc("POST /api/security/rules", s.createRule)
	mux.HandleFunc("PUT /api/security/rules/{id}", s.updateRule)
	mux.HandleFunc("DELETE /api/security/rules/{id}", s.deleteRule)
	mux.HandleFunc("POST /api/security/rules/test-cases", s.testRuleCases)
	mux.HandleFunc("POST /api/security/rules/batch-tests", s.startRuleBatchTests)
	mux.HandleFunc("GET /api/security/rules/batch-tests/{id}", s.getRuleBatchTests)
	mux.HandleFunc("POST /api/security/rules/batch-tests/{id}/cancel", s.cancelRuleBatchTests)
	return s
}

// Shutdown cancels and drains the owned batch manager.
func (s *handler) Shutdown(ctx context.Context) error { return s.batchTests.Shutdown(ctx) }
