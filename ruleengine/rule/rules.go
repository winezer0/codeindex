package rule

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/ruleengine/evidencekind"
)

const (
	invalidRuleConfirmationKind = "rule %q: unsupported confirmation_kind %q"
	invalidRuleMatch            = "rule %q: unsupported match strategy %q"
	ruleDescriptionRequired     = "rule %q: description must not be empty"
	ruleGraphFiltersMatch       = "rule %q: source_filters, sink_filters, and edge_filters require match call or taint"
	ruleSuffixMatch             = "rule %q: suffixes requires match direct and locate CODE"
	ruleDirectLocate            = "rule %q: match direct requires locate CODE"
)

// Rule is a unified single rule structure covering all scanning capabilities.
//
// Mode identifies graph-flow semantics. Locate independently identifies
// graph-node or source-code matching.
type Rule struct {
	ID        string `yaml:"id,omitempty" json:"id,omitempty"`
	CreatedAt string `yaml:"created_at,omitempty" json:"created_at,omitempty"`
	UpdatedAt string `yaml:"updated_at,omitempty" json:"updated_at,omitempty"`
	// ========== Common metadata (required for all rules) ==========
	// Name unique rule name, used for alert display and rule lookup
	Name string `yaml:"name" json:"name"`
	// Description risk description, describes the detection scenario for this rule
	Description string `yaml:"description" json:"description"`
	// Severity risk level: critical / high / medium / low / info.
	Severity Severity `yaml:"severity" json:"severity"`
	// Category risk category: command_injection, xss, crypto_misuse, etc.
	Category Category `yaml:"category" json:"category"`

	// ========== Global language filter (common to all modes) ==========
	// Languages specifies which languages the rule applies to; empty means all languages, e.g. ["go","java"]
	Languages []string `yaml:"languages,omitempty" json:"languages,omitempty"`
	// Suffixes selects CODE text files by case-insensitive filename suffix.
	Suffixes []string `yaml:"suffixes,omitempty" json:"suffixes,omitempty"`
	// TestCases contains embedded positive and negative fixtures for rule validation.
	TestCases []RuleTestCase `yaml:"test_cases,omitempty" json:"test_cases,omitempty"`

	// ========== Source/Sink core matching set ==========
	// Sources list of starting function names, supports wildcards/regex
	Sources []string `yaml:"sources,omitempty" json:"sources,omitempty"`
	// Sinks list of target dangerous functions / regex patterns
	Sinks []string `yaml:"sinks,omitempty" json:"sinks,omitempty"`
	// SourceFilters narrows source endpoint nodes after resolving source patterns.
	SourceFilters *EndpointFilters `yaml:"source_filters,omitempty" json:"source_filters,omitempty"`
	// SinkFilters narrows sink endpoint nodes; empty kinds use engine defaults for sink-reverse matching.
	SinkFilters *EndpointFilters `yaml:"sink_filters,omitempty" json:"sink_filters,omitempty"`

	// Sanitizers sanitization filter functions
	Sanitizers []string `yaml:"sanitizers,omitempty" json:"sanitizers,omitempty"`
	// Gadgets intermediate proxy functions
	Gadgets []string `yaml:"gadgets,omitempty" json:"gadgets,omitempty"`

	// ========== Traversal control parameters ==========
	// MaxDepth maximum call chain traversal depth
	MaxDepth int `yaml:"max_depth,omitempty" json:"max_depth,omitempty"`
	// EdgeFilters narrows graph edges traversed by CF/TF searches.
	EdgeFilters *EdgeFilters `yaml:"edge_filters,omitempty" json:"edge_filters,omitempty"`

	// Mode selects direct, call or taint matching independently of confirmation.
	// Endpoint presence selects forward, backward, or paired traversal.
	Mode RuleMode `yaml:"match" json:"match"`
	// ConfirmationKind explicitly selects the confirmation contract independently of matching.
	ConfirmationKind evidencekind.Kind `yaml:"confirmation_kind" json:"confirmation_kind"`
	// Locate explicitly selects graph-node or source-code matching.
	Locate LocateKind `yaml:"locate" json:"locate"`
}

// EndpointFilters narrows graph nodes matched as rule sources or sinks.
type EndpointFilters struct {
	Kinds    []string `yaml:"kinds,omitempty" json:"kinds,omitempty"`
	Packages []string `yaml:"packages,omitempty" json:"packages,omitempty"`
}

// EdgeFilters narrows graph path edges by semantic kind and evidence origin.
type EdgeFilters struct {
	Kinds   []string `yaml:"kinds,omitempty" json:"kinds,omitempty"`
	Origins []string `yaml:"origins,omitempty" json:"origins,omitempty"`
}

// RuleFile is the top-level root structure for a rule file.
type RuleFile struct {
	BuiltinRevision string `yaml:"builtin_revision,omitempty" json:"builtin_revision,omitempty"`
	Rules           []Rule `yaml:"rules" json:"rules"`
}

// GetMode returns the explicitly configured matching strategy.
func (r *Rule) GetMode() RuleMode { return r.Mode }

// GetLocate returns the explicitly configured matching location.
func (r *Rule) GetLocate() LocateKind { return r.Locate }

// Validate performs unified rule validation.
func (r *Rule) Validate() error {
	if strings.TrimSpace(r.Name) == "" {
		return fmt.Errorf("rule: name must not be empty")
	}
	if strings.TrimSpace(r.Description) == "" {
		return fmt.Errorf(ruleDescriptionRequired, r.Name)
	}
	if _, ok := SeverityRank(r.Severity); !ok {
		return fmt.Errorf("rule %q: unsupported severity %q", r.Name, r.Severity)
	}
	if strings.TrimSpace(string(r.Category)) == "" {
		return fmt.Errorf("rule %q: category must not be empty", r.Name)
	}
	if !evidencekind.Valid(r.ConfirmationKind) {
		return fmt.Errorf(invalidRuleConfirmationKind, r.Name, r.ConfirmationKind)
	}
	if r.Mode != ModeNone && r.Mode != ModeCF && r.Mode != ModeTF {
		return fmt.Errorf(invalidRuleMatch, r.Name, r.Mode)
	}
	if r.MaxDepth < 0 {
		return fmt.Errorf("rule %q: max_depth must not be negative", r.Name)
	}
	if err := validateEndpointFilters("source_filters", r.SourceFilters); err != nil {
		return err
	}
	if err := validateEndpointFilters("sink_filters", r.SinkFilters); err != nil {
		return err
	}
	if err := validateRuleTestCases(r); err != nil {
		return err
	}
	if r.EdgeFilters != nil {
		if err := validateNonEmptyValues("edge_filters.kinds", r.EdgeFilters.Kinds); err != nil {
			return err
		}
		if err := validateNonEmptyValues("edge_filters.origins", r.EdgeFilters.Origins); err != nil {
			return err
		}
	}
	mode := r.GetMode()
	locate := r.GetLocate()
	if mode == ModeNone && hasGraphFilters(r) {
		return fmt.Errorf(ruleGraphFiltersMatch, r.Name)
	}
	if _, err := r.TextSuffixes(); err != nil {
		return err
	}
	if len(r.Suffixes) > 0 && (locate != LocateCode || mode != ModeNone) {
		return fmt.Errorf(ruleSuffixMatch, r.Name)
	}
	if locate != LocateNode && locate != LocateCode {
		return fmt.Errorf("rule %q: unsupported locate %q", r.Name, locate)
	}
	if locate == LocateCode {
		if mode != ModeNone && mode != ModeCF && mode != ModeTF {
			return fmt.Errorf("rule %q: CODE matching does not support mode %q", r.Name, mode)
		}
		if mode == ModeCF || mode == ModeTF {
			if err := validateFlowEndpoints(mode, r.Sources, r.Sinks); err != nil {
				return err
			}
		} else if len(r.Sinks) == 0 {
			return fmt.Errorf("CODE matching: sinks (patterns) cannot be empty")
		}
		patterns := append([]string(nil), r.Sinks...)
		if mode == ModeCF || mode == ModeTF {
			patterns = append(patterns, r.Sources...)
		}
		for _, pattern := range patterns {
			if _, err := regexp.Compile(pattern); err != nil {
				return fmt.Errorf("CODE pattern %q: %w", pattern, err)
			}
		}
		if err := validateNonEmptyValues("sources", r.Sources); err != nil {
			return err
		}
		return validateNonEmptyValues("sinks", r.Sinks)
	}
	switch mode {
	case ModeCF:
		return validateFlowEndpoints(mode, r.Sources, r.Sinks)
	case ModeTF:
		return validateFlowEndpoints(mode, r.Sources, r.Sinks)
	case ModeNone:
		return fmt.Errorf(ruleDirectLocate, r.Name)
	default:
		return fmt.Errorf("unknown rule mode: %q", mode)
	}
}

// validateFlowEndpoints validates one-sided and paired flow endpoint shapes.
func validateFlowEndpoints(mode RuleMode, sources, sinks []string) error {
	if len(sources) == 0 && len(sinks) == 0 {
		return fmt.Errorf("%s mode: sources or sinks must not be empty", mode)
	}
	if err := validateNonEmptyValues("sources", sources); err != nil {
		return err
	}
	return validateNonEmptyValues("sinks", sinks)
}

// validateNonEmptyValues rejects empty entries in a rule string list.
func validateNonEmptyValues(field string, values []string) error {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("rule: %s must not contain empty values", field)
		}
	}
	return nil
}

func validateEndpointFilters(name string, filters *EndpointFilters) error {
	if filters == nil {
		return nil
	}
	if err := validateNonEmptyValues(name+".kinds", filters.Kinds); err != nil {
		return err
	}
	return validateNonEmptyValues(name+".packages", filters.Packages)
}

func hasGraphFilters(value *Rule) bool {
	return value != nil && ((value.SourceFilters != nil && (len(value.SourceFilters.Kinds) > 0 || len(value.SourceFilters.Packages) > 0)) ||
		(value.SinkFilters != nil && (len(value.SinkFilters.Kinds) > 0 || len(value.SinkFilters.Packages) > 0)) ||
		(value.EdgeFilters != nil && (len(value.EdgeFilters.Kinds) > 0 || len(value.EdgeFilters.Origins) > 0)))
}
