package rulehttp

import (
	"errors"
	rulebuiltin "github.com/winezer0/codeindex/ruleengine/builtin"
	"net/http"
	"sort"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
	"github.com/winezer0/codeindex/ruleengine/severity"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
)

const ruleCategoryContractsField = "category_contracts"

// builtinRule returns the immutable original even when replaced or disabled.
func (s *handler) builtinRule(w http.ResponseWriter, r *http.Request) {
	entries, err := rulebuiltin.List()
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
	s.transport.Error(w, http.StatusNotFound, errors.New(builtinNotFound))
}

type securityRule struct {
	BaseRevision     string                `json:"builtin_base_revision,omitempty"`
	BuiltinChanged   bool                  `json:"builtin_changed,omitempty"`
	BuiltinRevision  string                `json:"builtin_revision,omitempty"`
	Overridden       bool                  `json:"overridden,omitempty"`
	Disabled         bool                  `json:"disabled,omitempty"`
	ID               string                `json:"id,omitempty"`
	CreatedAt        string                `json:"created_at,omitempty"`
	UpdatedAt        string                `json:"updated_at,omitempty"`
	Name             string                `json:"name"`
	Description      string                `json:"description"`
	Severity         string                `json:"severity"`
	Category         string                `json:"category"`
	Mode             string                `json:"match"`
	ConfirmationKind string                `json:"confirmation_kind"`
	Locate           string                `json:"locate,omitempty"`
	Languages        []string              `json:"languages,omitempty"`
	Suffixes         []string              `json:"suffixes,omitempty"`
	Sources          []string              `json:"sources,omitempty"`
	Sinks            []string              `json:"sinks,omitempty"`
	SourceFilters    *rule.EndpointFilters `json:"source_filters,omitempty"`
	SinkFilters      *rule.EndpointFilters `json:"sink_filters,omitempty"`
	Sanitizers       []string              `json:"sanitizers,omitempty"`
	Gadgets          []string              `json:"gadgets,omitempty"`
	MaxDepth         int                   `json:"max_depth"`
	EdgeFilters      *rule.EdgeFilters     `json:"edge_filters,omitempty"`
	TestCases        []rule.RuleTestCase   `json:"test_cases,omitempty"`
	Origin           string                `json:"origin,omitempty"`
	Revision         string                `json:"revision,omitempty"`
}

// rules returns managed definitions and editor contracts.
func (s *handler) rules(w http.ResponseWriter, _ *http.Request) {
	if s.catalog == nil {
		s.transport.Error(w, http.StatusServiceUnavailable, errors.New(catalogUnavailable))
		return
	}
	var entries []rule.CatalogEntry
	if manager, ok := s.catalog.(interface {
		List() ([]rule.CatalogEntry, error)
	}); ok {
		var err error
		entries, err = manager.List()
		if err != nil {
			s.transport.Error(w, http.StatusInternalServerError, err)
			return
		}
	} else {
		catalog, err := s.catalog.Load()
		if err != nil {
			s.transport.Error(w, http.StatusInternalServerError, err)
			return
		}
		for _, current := range catalog.Rules {
			entries = append(entries, rule.CatalogEntry{Rule: current, Origin: rule.OriginUser})
		}
	}
	result := make([]securityRule, 0, len(entries))
	for index := range entries {
		entry := &entries[index]
		current := &entry.Rule
		result = append(result, securityRule{
			BaseRevision: entry.BaseRevision, BuiltinChanged: entry.BuiltinChanged,
			BuiltinRevision: entry.BuiltinRevision,
			Overridden:      entry.Overridden, Disabled: entry.Disabled,
			ID: current.ID, CreatedAt: current.CreatedAt, UpdatedAt: current.UpdatedAt, Origin: entry.Origin, Revision: entry.Revision, TestCases: append([]rule.RuleTestCase(nil), current.TestCases...),
			Name: current.Name, Description: current.Description, Severity: string(current.Severity),
			Category: string(current.Category), Mode: string(current.GetMode()), ConfirmationKind: string(current.ConfirmationKind), Locate: string(current.GetLocate()), Languages: append([]string(nil), current.Languages...), Suffixes: append([]string(nil), current.Suffixes...),
			Sources: append([]string(nil), current.Sources...), Sinks: append([]string(nil), current.Sinks...),
			SourceFilters: cloneEndpointFilters(current.SourceFilters), SinkFilters: cloneEndpointFilters(current.SinkFilters), Sanitizers: append([]string(nil), current.Sanitizers...),
			Gadgets: append([]string(nil), current.Gadgets...), MaxDepth: current.MaxDepth,
			EdgeFilters: cloneEdgeFilters(current.EdgeFilters),
		})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	kinds := basetypes.KnownEdgeKinds()
	edgeKinds := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		edgeKinds = append(edgeKinds, string(kind))
	}
	sort.Strings(edgeKinds)
	languages := builtin.GetRegisteredLanguages()
	sort.Strings(languages)
	levels := make([]string, 0, len(severity.Levels()))
	for _, level := range severity.Levels() {
		levels = append(levels, string(level))
	}
	contracts := map[string][]string{}
	if source, ok := s.catalog.(interface{ Contracts() map[string][]string }); ok {
		contracts = source.Contracts()
	}
	response := map[string]any{"rules": result, "edge_kinds": edgeKinds, "languages": languages, "severities": levels, ruleCategoryContractsField: contracts}
	bundleDigest, err := rulebuiltin.Digest()
	if err != nil {
		s.transport.Error(w, http.StatusInternalServerError, err)
		return
	}
	response["builtin_digest"] = bundleDigest
	if source, ok := s.catalog.(interface {
		Policy() (scanconfig.Policy, error)
	}); ok {
		policy, err := source.Policy()
		if err != nil {
			s.transport.Error(w, http.StatusInternalServerError, err)
			return
		}
		response["policy"] = policy
	}
	s.transport.JSON(w, http.StatusOK, response)
}

// cloneEndpointFilters detaches endpoint constraints from the loaded snapshot.
func cloneEndpointFilters(input *rule.EndpointFilters) *rule.EndpointFilters {
	if input == nil {
		return nil
	}
	return &rule.EndpointFilters{Kinds: append([]string(nil), input.Kinds...), Packages: append([]string(nil), input.Packages...)}
}

// cloneEdgeFilters detaches edge constraints from the loaded snapshot.
func cloneEdgeFilters(input *rule.EdgeFilters) *rule.EdgeFilters {
	if input == nil {
		return nil
	}
	return &rule.EdgeFilters{Kinds: append([]string(nil), input.Kinds...), Origins: append([]string(nil), input.Origins...)}
}
