package rulehttp

import (
	"errors"
	"net/http"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/rulecheck"
	"github.com/winezer0/codeindex/ruleengine/rulecheck/batch"
)

type writableRuleCatalog interface {
	List() ([]rule.CatalogEntry, error)
	Save(rule.Rule, string) (rule.CatalogEntry, error)
	Delete(string, string) error
}

type saveRuleRequest struct {
	Rule     rule.Rule `json:"rule"`
	Revision string    `json:"revision"`
}

type testRuleRequest struct {
	Rule      rule.Rule `json:"rule"`
	CaseIndex *int      `json:"case_index,omitempty"`
}

// writableRules checks whether the host supports user rule mutations.
func (s *handler) writableRules(w http.ResponseWriter) (writableRuleCatalog, bool) {
	catalog, ok := s.catalog.(writableRuleCatalog)
	if !ok {
		s.transport.Error(w, http.StatusServiceUnavailable, errors.New(writableCatalogUnavailable))
	}
	return catalog, ok
}

// ruleDetail returns one managed definition with source metadata.
func (s *handler) ruleDetail(w http.ResponseWriter, r *http.Request) {
	catalog, ok := s.catalog.(interface {
		List() ([]rule.CatalogEntry, error)
	})
	if !ok {
		s.transport.Error(w, http.StatusServiceUnavailable, errors.New(catalogUnavailable))
		return
	}
	entries, err := catalog.List()
	if err != nil {
		s.transport.Error(w, http.StatusInternalServerError, err)
		return
	}
	for _, entry := range entries {
		if entry.Rule.ID == r.PathValue("id") {
			s.transport.JSON(w, http.StatusOK, map[string]any{"entry": entry})
			return
		}
	}
	s.transport.Error(w, http.StatusNotFound, errors.New(ruleNotFound))
}

// createRule validates and saves a new user definition.
func (s *handler) createRule(w http.ResponseWriter, r *http.Request) {
	catalog, ok := s.writableRules(w)
	if !ok {
		return
	}
	var input saveRuleRequest
	if err := s.transport.Decode(w, r, &input); err != nil {
		s.transport.Error(w, http.StatusBadRequest, err)
		return
	}
	if input.Revision != "" {
		s.transport.Error(w, http.StatusBadRequest, errors.New(newRevisionForbidden))
		return
	}
	entry, err := catalog.Save(input.Rule, "")
	if err != nil {
		s.transport.Error(w, http.StatusBadRequest, err)
		return
	}
	s.respondSavedRule(w, r, entry)
}

// updateRule checks the requested identity before replacing a user definition.
func (s *handler) updateRule(w http.ResponseWriter, r *http.Request) {
	catalog, ok := s.writableRules(w)
	if !ok {
		return
	}
	var input saveRuleRequest
	if err := s.transport.Decode(w, r, &input); err != nil {
		s.transport.Error(w, http.StatusBadRequest, err)
		return
	}
	if input.Rule.ID != r.PathValue("id") {
		s.transport.Error(w, http.StatusBadRequest, errors.New(ruleIDMismatch))
		return
	}
	entries, err := catalog.List()
	if err != nil {
		s.transport.Error(w, http.StatusInternalServerError, err)
		return
	}
	found := false
	for _, entry := range entries {
		if entry.Rule.ID == input.Rule.ID {
			found = true
			break
		}
	}
	if !found {
		s.transport.Error(w, http.StatusNotFound, errors.New(ruleNotFound))
		return
	}
	entry, err := catalog.Save(input.Rule, input.Revision)
	if err != nil {
		s.transport.Error(w, http.StatusConflict, err)
		return
	}
	s.respondSavedRule(w, r, entry)
}

// respondSavedRule returns the saved entry in the management contract.
func (s *handler) respondSavedRule(w http.ResponseWriter, r *http.Request, entry rule.CatalogEntry) {
	var report *rulecheck.TestReport
	if len(entry.Rule.TestCases) > 0 {
		result, err := rulecheck.ValidateTestCases(r.Context(), &entry.Rule)
		if err != nil {
			s.transport.JSON(w, http.StatusOK, map[string]any{"entry": entry, "test_error": err.Error()})
			return
		}
		report = &result
	}
	s.transport.JSON(w, http.StatusOK, map[string]any{"entry": entry, "test_report": report})
}

// deleteRule deletes only a revision-matching user definition.
func (s *handler) deleteRule(w http.ResponseWriter, r *http.Request) {
	catalog, ok := s.writableRules(w)
	if !ok {
		return
	}
	if err := catalog.Delete(r.PathValue("id"), r.URL.Query().Get("revision")); err != nil {
		s.transport.Error(w, http.StatusConflict, err)
		return
	}
	s.transport.JSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// testRuleCases executes deterministic draft fixtures without a project index.
func (s *handler) testRuleCases(w http.ResponseWriter, r *http.Request) {
	var input testRuleRequest
	if err := s.transport.Decode(w, r, &input); err != nil {
		s.transport.Error(w, http.StatusBadRequest, err)
		return
	}
	if input.CaseIndex != nil {
		if *input.CaseIndex < 0 || *input.CaseIndex >= len(input.Rule.TestCases) {
			s.transport.Error(w, http.StatusBadRequest, errors.New(caseIndexOutOfRange))
			return
		}
		input.Rule.TestCases = []rule.RuleTestCase{input.Rule.TestCases[*input.CaseIndex]}
	}
	report, err := rulecheck.ValidateTestCases(r.Context(), &input.Rule)
	if err != nil {
		s.transport.Error(w, http.StatusBadRequest, err)
		return
	}
	s.transport.JSON(w, http.StatusOK, report)
}

type startRuleBatchRequest struct {
	Rules []batch.Target `json:"rules"`
}

// startRuleBatchTests starts a revision-pinned batch owned by the HTTP lifecycle.
func (s *handler) startRuleBatchTests(w http.ResponseWriter, r *http.Request) {
	var input startRuleBatchRequest
	if err := s.transport.Decode(w, r, &input); err != nil {
		s.transport.Error(w, http.StatusBadRequest, err)
		return
	}
	catalog, ok := s.catalog.(interface {
		List() ([]rule.CatalogEntry, error)
	})
	if !ok {
		s.transport.Error(w, http.StatusServiceUnavailable, errors.New(catalogUnavailable))
		return
	}
	entries, err := catalog.List()
	if err != nil {
		s.transport.Error(w, http.StatusInternalServerError, err)
		return
	}
	run, err := s.batchTests.Start(entries, input.Rules)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, batch.ErrActive) {
			status = http.StatusConflict
		}
		if errors.Is(err, batch.ErrClosed) {
			status = http.StatusServiceUnavailable
		}
		s.transport.Error(w, status, err)
		return
	}
	s.transport.JSON(w, http.StatusAccepted, run)
}

// getRuleBatchTests returns progress for an existing batch.
func (s *handler) getRuleBatchTests(w http.ResponseWriter, r *http.Request) {
	run, ok := s.batchTests.Get(r.PathValue("id"))
	if !ok {
		s.transport.Error(w, http.StatusNotFound, errors.New(batchNotFound))
		return
	}
	s.transport.JSON(w, http.StatusOK, run)
}

// cancelRuleBatchTests requests cancellation without dropping completed results.
func (s *handler) cancelRuleBatchTests(w http.ResponseWriter, r *http.Request) {
	run, ok := s.batchTests.Cancel(r.PathValue("id"))
	if !ok {
		s.transport.Error(w, http.StatusNotFound, errors.New(batchNotFound))
		return
	}
	s.transport.JSON(w, http.StatusOK, run)
}
