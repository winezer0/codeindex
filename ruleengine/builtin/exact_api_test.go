package builtin

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

// TestExactAPIDiscoveryKeepsNeighboringSymbolsSeparate exercises the actual embedded selectors.
func TestExactAPIDiscoveryKeepsNeighboringSymbolsSeparate(t *testing.T) {
	entries, err := List()
	require.NoError(t, err)
	byID := make(map[string]rule.Rule, len(entries))
	for _, entry := range entries {
		byID[entry.Rule.ID] = entry.Rule
	}
	for _, test := range []struct{ id, wanted, other string }{
		{"builtin-go-command-injection-01", "os/exec.Command", "os/exec.CommandContext"},
		{"builtin-go-command-injection-02", "os/exec.CommandContext", "os/exec.CommandContextSuffix"},
		{"builtin-go-file-read-01", "os.Open", "os.OpenFile"},
		{"builtin-go-file-read-02", "os.OpenFile", "os.OpenFileSuffix"},
		{"builtin-go-path-traversal-01", "path/filepath.Join", "path.Join"},
		{"builtin-go-path-traversal-02", "path.Join", "path/filepath.Join"},
	} {
		t.Run(test.id, func(t *testing.T) {
			current, found := byID[test.id]
			require.True(t, found)
			require.Len(t, current.Sinks, 1)
			selector, err := rule.CompileEndpointDiscoverySelector(current.Sinks[0])
			require.NoError(t, err)
			require.True(t, selector.Matches("", test.wanted))
			require.False(t, selector.Matches("", test.other))
			require.False(t, selector.Matches("", "unrelated."+test.wanted))
		})
	}
}
