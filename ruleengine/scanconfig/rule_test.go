package scanconfig

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/duration"
	"gopkg.in/yaml.v3"
)

// TestRuleConfigYAML preserves portable execution settings and omits presentation-only language.
func TestRuleConfigYAML(t *testing.T) {
	var config RuleConfig
	require.NoError(t, yaml.Unmarshal([]byte("concurrency: 3\ntimeout: 2m\ndisable: true\n"), &config))
	require.Equal(t, RuleConfig{Concurrency: 3, Timeout: duration.Duration(2 * time.Minute), Disable: true}, config)
	config.ReportLanguage = "zh"
	data, err := yaml.Marshal(config)
	require.NoError(t, err)
	require.Equal(t, "concurrency: 3\ntimeout: 2m0s\ndisable: true\n", string(data))
	var reopened RuleConfig
	require.NoError(t, yaml.Unmarshal(data, &reopened))
	config.ReportLanguage = ""
	require.Equal(t, config, reopened)
	require.Error(t, yaml.Unmarshal([]byte("timeout: invalid\n"), &reopened))
}
