package valueendpoint

import (
	"github.com/stretchr/testify/require"
	"testing"
)

// TestTargetOrigins preserves discovered roots and explicit shared-sink alternatives.
func TestTargetOrigins(t *testing.T) {
	require.Nil(t, TargetOrigins(nil))
	require.Nil(t, TargetOrigins([]Endpoint{{ID: "Write", RootID: "Write"}}))
	got := TargetOrigins([]Endpoint{{ID: "Write", RootID: "Output"}, {ID: "Write", RootID: "handler"}, {ID: "Write", RootID: "Output"}, {ID: "Write", RootID: "Write"}})
	require.Equal(t, map[string][]string{"Write": {"Output", "handler", "Write"}}, got)
}
