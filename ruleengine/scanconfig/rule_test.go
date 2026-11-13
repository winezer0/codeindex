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

// TestBuiltinDefaults verifies omitted and explicit startup switches after YAML decoding.
func TestBuiltinDefaults(t *testing.T) {
	for _, scenario := range []struct {
		name string
		yaml string
		want bool
	}{
		{name: "omitted", yaml: "{}", want: true},
		{name: "enabled", yaml: "builtin_enabled: true", want: true},
		{name: "disabled", yaml: "builtin_enabled: false", want: false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var config RuleConfig
			require.NoError(t, yaml.Unmarshal([]byte(scenario.yaml), &config))
			require.Equal(t, scenario.want, config.BuiltinsEnabled())
		})
	}
}
