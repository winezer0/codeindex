package builtin

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestListenerRuleRemainsAReviewSignal keeps deterministic matching separate from vulnerability confirmation.
func TestListenerRuleRemainsAReviewSignal(t *testing.T) {
	entries, err := List()
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.Rule.ID != "builtin-go-network-bind-02" {
			continue
		}
		require.Equal(t, "Review the HTTP listener address and intended access boundary. Listening on all interfaces is common for public services and is not itself a vulnerability. Confirm only an independently evidenced violation of a required restriction; an API match alone establishes no unauthorized access.", entry.Rule.Description)
		require.Equal(t, []string{"net/http.ListenAndServe"}, entry.Rule.Sinks)
		require.Equal(t, "call", string(entry.Rule.Mode))
		require.Len(t, entry.Rule.TestCases, 2)
		return
	}
	t.Fatal("listener review rule disappeared")
}

// TestPublishedBundle verifies stable identities, revisions and detached language views.
func TestPublishedBundle(t *testing.T) {
	entries, err := List()
	require.NoError(t, err)
	require.Len(t, entries, 84)
	previous := ""
	for _, entry := range entries {
		require.Greater(t, entry.Rule.ID, previous)
		require.Equal(t, "builtin", entry.Origin)
		require.Len(t, entry.Revision, 64)
		previous = entry.Rule.ID
	}
	first, err := Digest()
	require.NoError(t, err)
	second, err := Digest()
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Len(t, first, 64)
	selected, err := Load("go")
	require.NoError(t, err)
	require.NotEmpty(t, selected.Rules)
	for _, current := range selected.Rules {
		require.Contains(t, current.Languages, "go")
	}
	name := selected.Rules[0].Name
	selected.Rules[0].Name = "mutated"
	again, err := Load("go")
	require.NoError(t, err)
	require.Equal(t, name, again.Rules[0].Name)
	missing, err := Load("unsupported-language")
	require.NoError(t, err)
	require.Empty(t, missing.Rules)
}
