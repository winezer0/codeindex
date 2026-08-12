// Package userrules loads user-defined TOML rules into detector registries。
package userrules

import (
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/winezer0/codeindex/others/astquery/detector"
)

// [[rule]]
// name        = "feature-flag-register"
// description = "calls to flags.Register"
// domain      = "feature_flag"
// severity    = "info"
// tags        = ["flags"]
// [rule.query]
// go = '(call_expression function: (selector_expression ...)) @match'
type userRuleFile struct {
	Rule []userRule `toml:"rule"`
}

type userRule struct {
	Name        string `toml:"name"`
	Description string `toml:"description"`
	// feature_flag / i18n / event_bus / custom. It becomes a tag so
	// `analyze kind=domain tag:<domain>` filters to it.
	Domain   string   `toml:"domain"`
	Severity string   `toml:"severity"`
	Tags     []string `toml:"tags"`
	// S-expression. A capture named `match` anchors the row.
	Query map[string]string `toml:"query"`
}

// LoadUserRulesData parses TOML rules and registers them in the default registry。
func LoadUserRulesData(data []byte) (int, error) {
	return LoadUserRulesDataInto(data, detector.DefaultRegistry)
}

// LoadUserRulesDataInto parses TOML rules into the supplied registry.
// LoadUserRulesDataInto parses TOML rules and registers them in registry。
func LoadUserRulesDataInto(data []byte, registry *detector.Registry) (int, error) {
	if registry == nil {
		return 0, fmt.Errorf("astquery: user rules registry is nil")
	}
	var f userRuleFile
	if err := toml.Unmarshal(data, &f); err != nil {
		return 0, fmt.Errorf("astquery: parse user rules: %w", err)
	}
	n := 0
	for _, r := range f.Rule {
		d, err := r.toDetector()
		if err != nil {
			return n, err
		}
		if err := registry.Register(d); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// LoadUserRulesFile reads a TOML rule file into the default registry。
func LoadUserRulesFile(path string) (int, error) {
	return LoadUserRulesFileInto(path, detector.DefaultRegistry)
}

// LoadUserRulesFileInto reads a TOML file into the supplied registry.
// LoadUserRulesFileInto reads a TOML rule file into registry。
func LoadUserRulesFileInto(path string, registry *detector.Registry) (int, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is operator-supplied config
	if err != nil {
		return 0, fmt.Errorf("astquery: read user rules %s: %w", path, err)
	}
	return LoadUserRulesDataInto(data, registry)
}

func (r userRule) toDetector() (*detector.Detector, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return nil, fmt.Errorf("astquery: user rule missing name")
	}
	langs := map[string]string{}
	for lang, q := range r.Query {
		lang = strings.ToLower(strings.TrimSpace(lang))
		q = strings.TrimSpace(q)
		if lang != "" && q != "" {
			langs[lang] = q
		}
	}
	if len(langs) == 0 {
		return nil, fmt.Errorf("astquery: user rule %q has no query patterns", name)
	}
	domain := strings.TrimSpace(r.Domain)
	if domain == "" {
		domain = "custom"
	}
	severity := strings.TrimSpace(r.Severity)
	if severity == "" {
		severity = "info"
	}
	desc := strings.TrimSpace(r.Description)
	if desc == "" {
		desc = "user-defined " + domain + " rule"
	}
	tags := append([]string{"user-rule", domain}, r.Tags...)
	return &detector.Detector{
		Name:         "user:" + name,
		Description:  desc,
		Severity:     severity,
		Category:     "domain",
		Tags:         tags,
		Languages:    langs,
		ExcludeTests: false,
	}, nil
}
