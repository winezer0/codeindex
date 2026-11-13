package rulehttp

import (
	"errors"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
	"net/http"
)

type policyCatalog interface {
	Policy() (scanconfig.Policy, error)
	UpdatePolicy(scanconfig.Policy) (scanconfig.Policy, error)
}

// rulePolicy reads or updates source policy without reopening project resources.
func (s *handler) rulePolicy(w http.ResponseWriter, r *http.Request) {
	catalog, ok := s.catalog.(policyCatalog)
	if !ok {
		s.transport.Error(w, http.StatusServiceUnavailable, errors.New(policyUnavailable))
		return
	}
	var result scanconfig.Policy
	var err error
	if r.Method == http.MethodPut {
		var input scanconfig.Policy
		if err = s.transport.Decode(w, r, &input); err != nil {
			s.transport.Error(w, http.StatusBadRequest, err)
			return
		}
		result, err = catalog.UpdatePolicy(input)
	} else {
		result, err = catalog.Policy()
	}
	if err != nil {
		s.transport.Error(w, http.StatusConflict, err)
		return
	}
	s.transport.JSON(w, http.StatusOK, result)
}
