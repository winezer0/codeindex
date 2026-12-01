package indexer

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestMetaOwnershipCounts separates shared source containers from independent clone obligations.
func TestMetaOwnershipCounts(t *testing.T) {
	child := map[string]any{"items": []string{"original"}}
	root := map[string]any{"left": child, "right": child}
	stats := newMetaOwnershipStats()
	require.NoError(t, inspectMetaRoot(stats, &stats.Nodes, root, 1))
	require.NoError(t, inspectMetaRoot(stats, &stats.Edges, root, 2))
	require.Equal(t, 2, len(stats.Maps))
	require.Equal(t, 6, stats.MapOccurrences)
	require.Equal(t, 2, stats.MapWithinOwnerRepeats)
	require.Equal(t, 3, stats.MapAcrossOwnerRepeats)
	require.Equal(t, 1, len(stats.MutableSlices))
	require.Equal(t, 4, stats.SliceOccurrences)
	require.Equal(t, 2, stats.SliceWithinOwnerRepeats)
	require.Equal(t, 2, stats.SliceAcrossOwnerRepeats)
	// The existing contract separates siblings even when source metadata shares a map.
	first, second := graphcopy.CloneMeta(root), graphcopy.CloneMeta(root)
	first["left"].(map[string]any)["items"].([]string)[0] = "changed"
	require.Equal(t, "original", first["right"].(map[string]any)["items"].([]string)[0])
	require.Equal(t, "original", second["left"].(map[string]any)["items"].([]string)[0])
	require.Equal(t, "original", child["items"].([]string)[0])
	require.Equal(t, root["left"], root["right"])
}

// TestMetaOwnershipBounds rejects cycles and keeps nil and empty ownership counters separate.
func TestMetaOwnershipBounds(t *testing.T) {
	stats := newMetaOwnershipStats()
	require.NoError(t, inspectMetaRoot(stats, &stats.Nodes, nil, 1))
	require.NoError(t, inspectMetaRoot(stats, &stats.Nodes, map[string]any{}, 2))
	require.Equal(t, 1, stats.Nodes.NilMaps)
	require.Equal(t, 1, stats.Nodes.EmptyMaps)
	cycle := map[string]any{}
	cycle["self"] = cycle
	require.ErrorContains(t, inspectMetaRoot(stats, &stats.Nodes, cycle, 3), "nesting")
}
