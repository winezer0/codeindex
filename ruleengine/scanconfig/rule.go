// Package scanconfig defines scan-engine configuration models.
package scanconfig

import "github.com/winezer0/codeindex/pkg/duration"

// RuleConfig defines deterministic rule-engine execution settings.
type RuleConfig struct {
	BuiltinEnabled *bool             `yaml:"builtin_enabled,omitempty"`
	UserDir        string            `yaml:"user_dir,omitempty"`
	DisabledIDs    []string          `yaml:"disabled_ids,omitempty"`
	Concurrency    int               `yaml:"concurrency"`
	Timeout        duration.Duration `yaml:"timeout"`
	ReportLanguage string            `yaml:"-"`
	Disable        bool              `yaml:"disable"`
}

// BuiltinsEnabled treats an omitted source switch as enabled.
func (config RuleConfig) BuiltinsEnabled() bool {
	return config.BuiltinEnabled == nil || *config.BuiltinEnabled
}
