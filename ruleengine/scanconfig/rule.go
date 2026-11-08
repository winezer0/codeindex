// Package scanconfig defines scan-engine configuration models.
package scanconfig

import "github.com/winezer0/codeindex/pkg/duration"

// RuleConfig defines deterministic rule-engine execution settings.
type RuleConfig struct {
	Concurrency    int               `yaml:"concurrency"`
	Timeout        duration.Duration `yaml:"timeout"`
	ReportLanguage string            `yaml:"-"`
	Disable        bool              `yaml:"disable"`
}
