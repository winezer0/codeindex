package graph_store

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNodeOrdinalsExhaustion ensures that a batch cannot publish a partial mapping.
func TestNodeOrdinalsExhaustion(t *testing.T) {
	index := NodeOrdinals{high: math.MaxInt64 - 1}
	require.ErrorIs(t, index.Add([]string{"a", "b"}), ErrNodeOrdinalExhausted)
	require.Zero(t, index.Ordinal("a"))
	require.NoError(t, index.Add([]string{"", "b", "b"}))
	require.Equal(t, int64(math.MaxInt64), index.Ordinal("b"))
	require.Equal(t, "b", index.ID(math.MaxInt64))
	_, err := index.Reconcile([]string{"b", "c"})
	require.ErrorIs(t, err, ErrNodeOrdinalExhausted)
	index.Remove("b")
	require.ErrorIs(t, index.Add([]string{"b"}), ErrNodeOrdinalExhausted)
}

func TestNodeOrdinalsPreserveSurvivorsAndRetireDeletedIDs(t *testing.T) {
	var index NodeOrdinals
	require.NoError(t, index.Add([]string{""}))
	require.NoError(t, index.Add([]string{"b", "a"}))
	require.NoError(t, index.Add([]string{"b"}))
	require.Equal(t, int64(1), index.Ordinal("a"))
	require.Equal(t, int64(2), index.Ordinal("b"))
	replacement, err := index.Reconcile([]string{"c", "b"})
	require.NoError(t, err)
	require.Equal(t, "b", replacement.ID(2))
	require.Equal(t, "c", replacement.ID(3))
	require.Empty(t, replacement.ID(1))
	require.Equal(t, "a", index.ID(1))
	copy := replacement.Clone()
	copy.Remove("c")
	require.NoError(t, copy.Add([]string{"c"}))
	require.Equal(t, int64(4), copy.Ordinal("c"))
	require.Equal(t, int64(3), replacement.Ordinal("c"))
}
