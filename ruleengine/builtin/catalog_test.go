package builtin

import (
	"testing"

	"github.com/stretchr/testify/require"
)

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
