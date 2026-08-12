// Package detector defines immutable query detectors and their registry.
package detector

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/parser/prequery"
)

const (
	CategorySAST        = "sast"
	CategoryHygiene     = "hygiene"
	CategoryCorrectness = "correctness"
	CategoryPerformance = "performance"
	CategoryReview      = "review"
	CategoryDomain      = "domain"
)

// Detector is a named AST rule with language-specific tree-sitter queries.
type Detector struct {
	Name         string
	Description  string
	Severity     string
	Category     string
	CWE          string
	OWASP        string
	Tags         []string
	References   []string
	Languages    map[string]string
	ExcludeTests bool
	PostFilter   func(prequery.QueryResult, []byte) bool
}

// RuleSpec is the compact definition used by built-in rule packs.
type RuleSpec struct {
	Name         string
	Description  string
	Severity     string
	CWE          string
	OWASP        string
	Category     string
	Tags         []string
	References   []string
	Pat          map[string]string
	PostFilter   func(prequery.QueryResult, []byte) bool
	ExcludeTests *bool
}

// ToDetector converts a rule definition to a normalized detector.
func (s RuleSpec) ToDetector() *Detector {
	excludeTests := true
	if s.ExcludeTests != nil {
		excludeTests = *s.ExcludeTests
	}
	category := s.Category
	if category == "" {
		category = CategorySAST
	}
	severity := s.Severity
	if severity == "" {
		severity = "warning"
	}
	return &Detector{
		Name:         s.Name,
		Description:  s.Description,
		Severity:     severity,
		Category:     category,
		CWE:          s.CWE,
		OWASP:        s.OWASP,
		Tags:         append([]string(nil), s.Tags...),
		References:   append([]string(nil), s.References...),
		Languages:    cloneQueries(s.Pat),
		ExcludeTests: excludeTests,
		PostFilter:   s.PostFilter,
	}
}

// Registry stores detectors by stable name.
type Registry struct {
	mu        sync.RWMutex
	detectors map[string]*Detector
}

// NewRegistry creates an empty detector registry.
func NewRegistry() *Registry {
	return &Registry{detectors: make(map[string]*Detector)}
}

// DefaultRegistry is the registry used by the bundled rule pack and query engine.
var DefaultRegistry = NewRegistry()

// Register adds a detector and rejects duplicate names.
func (r *Registry) Register(d *Detector) error {
	if r == nil {
		return fmt.Errorf("detector: nil registry")
	}
	if d == nil {
		return fmt.Errorf("detector: nil detector")
	}
	copy := normalize(*d)
	if copy.Name == "" {
		return fmt.Errorf("detector: detector name is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.detectors[copy.Name]; exists {
		return fmt.Errorf("detector: duplicate detector %q", copy.Name)
	}
	r.detectors[copy.Name] = &copy
	return nil
}

// MustRegister adds a detector and panics when the definition is invalid.
func (r *Registry) MustRegister(d *Detector) {
	if err := r.Register(d); err != nil {
		panic(err)
	}
}

// Lookup returns an isolated detector snapshot by name.
func (r *Registry) Lookup(name string) *Detector {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	d := r.detectors[name]
	r.mu.RUnlock()
	if d == nil {
		return nil
	}
	copy := normalize(*d)
	return &copy
}

// List returns registered detector names in stable order.
func (r *Registry) List() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	names := make([]string, 0, len(r.detectors))
	for name := range r.detectors {
		names = append(names, name)
	}
	r.mu.RUnlock()
	sort.Strings(names)
	return names
}

// Describe returns read-only metadata for all registered detectors.
func (r *Registry) Describe() []DetectorInfo {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	out := make([]DetectorInfo, 0, len(r.detectors))
	for _, d := range r.detectors {
		langs := make([]string, 0, len(d.Languages))
		for lang := range d.Languages {
			langs = append(langs, lang)
		}
		sort.Strings(langs)
		out = append(out, DetectorInfo{
			Name: d.Name, Description: d.Description, Severity: d.Severity,
			Category: d.Category, CWE: d.CWE, OWASP: d.OWASP,
			Tags:       append([]string(nil), d.Tags...),
			References: append([]string(nil), d.References...), Languages: langs,
		})
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ByCategory returns detector snapshots matching any requested category.
func (r *Registry) ByCategory(categories ...string) []*Detector {
	wanted := make(map[string]struct{}, len(categories))
	for _, category := range categories {
		if category = strings.ToLower(strings.TrimSpace(category)); category != "" {
			wanted[category] = struct{}{}
		}
	}
	if r == nil {
		return nil
	}
	r.mu.RLock()
	out := make([]*Detector, 0, len(r.detectors))
	for _, d := range r.detectors {
		if len(wanted) > 0 {
			if _, ok := wanted[strings.ToLower(d.Category)]; !ok {
				continue
			}
		}
		copy := normalize(*d)
		out = append(out, &copy)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// RegisterDetector registers a bundled detector in the default registry.
func RegisterDetector(d *Detector) { DefaultRegistry.MustRegister(d) }

// ListDetectors lists detectors in the default registry.
func ListDetectors() []string { return DefaultRegistry.List() }

// DescribeDetectors describes detectors in the default registry.
func DescribeDetectors() []DetectorInfo { return DefaultRegistry.Describe() }

// DetectorsByCategory filters detectors in the default registry.
func DetectorsByCategory(categories ...string) []*Detector {
	return DefaultRegistry.ByCategory(categories...)
}

// LookupDetector returns a detector snapshot from the default registry.
func LookupDetector(name string) *Detector { return DefaultRegistry.Lookup(name) }

// DetectorInfo is the serializable detector metadata projection.
type DetectorInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Severity    string   `json:"severity"`
	Category    string   `json:"category,omitempty"`
	CWE         string   `json:"cwe,omitempty"`
	OWASP       string   `json:"owasp,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	References  []string `json:"references,omitempty"`
	Languages   []string `json:"languages"`
}

func normalize(d Detector) Detector {
	d.Name = strings.TrimSpace(d.Name)
	if d.Severity == "" {
		d.Severity = "warning"
	}
	d.Tags = append([]string(nil), d.Tags...)
	d.References = append([]string(nil), d.References...)
	d.Languages = cloneQueries(d.Languages)
	return d
}

func cloneQueries(queries map[string]string) map[string]string {
	if len(queries) == 0 {
		return nil
	}
	clone := make(map[string]string, len(queries))
	for language, pattern := range queries {
		clone[strings.ToLower(strings.TrimSpace(language))] = pattern
	}
	return clone
}
