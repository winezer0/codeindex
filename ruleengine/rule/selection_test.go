package rule

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRuleSelection preserves ID identity and provenance without aliasing a running snapshot.
func TestRuleSelection(t *testing.T) {
	input := &RuleSet{Rules: []Rule{{ID: "one", Name: "same", Sinks: []string{"first"}}, {ID: "two", Name: "same", Sinks: []string{"second"}}}, Sources: map[string]RuleSource{"two": {Origin: OriginUser, Revision: "revision"}}}
	for _, test := range []struct {
		name string
		ids  []string
		want []string
		err  string
	}{
		{name: "default", want: []string{"one", "two"}},
		{name: "explicit empty", ids: []string{}, err: "no executable rules selected"},
		{name: "identity", ids: []string{"two", "two", "one"}, want: []string{"two", "one"}},
		{name: "unknown", ids: []string{"missing"}, err: `unknown or disabled rule ID "missing"`},
		{name: "blank", ids: []string{""}, err: `unknown or disabled rule ID ""`},
	} {
		t.Run(test.name, func(t *testing.T) {
			selected, err := input.SelectIDs(test.ids)
			if test.err != "" {
				require.EqualError(t, err, test.err)
				return
			}
			require.NoError(t, err)
			ids := []string{}
			for _, current := range selected.Rules {
				ids = append(ids, current.ID)
			}
			require.Equal(t, test.want, ids)
			require.Equal(t, input.Sources["two"], selected.Sources["two"])
			selected.Rules[0].Sinks[0] = "changed"
			require.Equal(t, "first", input.Rules[0].Sinks[0])
			require.Equal(t, "second", input.Rules[1].Sinks[0])
		})
	}
	_, err := (&RuleSet{Rules: []Rule{{ID: "one"}, {ID: "one"}}}).SelectIDs([]string{"one"})
	require.EqualError(t, err, `duplicate rule ID "one" in execution snapshot`)
	var missing *RuleSet
	all, err := missing.SelectIDs(nil)
	require.NoError(t, err)
	require.Nil(t, all)
	_, err = missing.SelectIDs([]string{"one"})
	require.EqualError(t, err, `unknown or disabled rule ID "one"`)
}
