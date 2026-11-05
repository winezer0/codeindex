package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// assertFullValueGoLocationRegression gates completed location behavior in both directions and stores.
func assertFullValueGoLocationRegression(t *testing.T, sample fullValueBaselineCase, result graphquery.QueryResult) {
	t.Helper()
	if sample.Name == "nested_field" || sample.Name == "nested_key" {
		require.NotEmpty(t, result.Paths)
	}
	if sample.Name == "nested_key_distinct" {
		require.Empty(t, result.Paths)
	}
	if sample.Expected == "incomplete" {
		var codes []string
		for _, gap := range result.Gaps {
			if gap.Code != graphquery.GapNoPath {
				codes = append(codes, gap.Code)
			}
		}
		require.NotEmpty(t, codes, "incomplete analysis must retain an explicit loss")
	}
	switch sample.Name {
	case "loop_field", "loop_key", "loop_nested", "loop_chain":
		require.NotEmpty(t, result.Paths, "missing loop-carried value: %s", sample.Name)
	case "loop_distinct", "loop_after":
		require.Empty(t, result.Paths, "unrelated loop value: %s", sample.Name)
	case "field_distinct", "map_distinct_key", "map_distinct_object", "array_distinct", "overwrite", "call_isolation", "slot_negative", "callback_unused", "callback_isolation", "channel_distinct", "cross_field_overwrite", "cross_field_distinct", "cross_field_after", "channel_parameter_distinct":
		require.Empty(t, result.Paths, "provably independent location: %s", sample.Name)
	case "direct", "field_same", "map_same", "map_empty_key", "slice_same", "array_same", "alias", "slice_alias", "map_dynamic", "branch", "cross_return", "slot_positive", "range_value", "cross_field", "callback", "async_channel", "channel_alias", "composite_map", "channel_named", "channel_parameters":
		require.NotEmpty(t, result.Paths, "missing reaching location: %s", sample.Name)
	}
	switch sample.Name {
	case "map_dynamic", "branch", "async_channel", "channel_alias", "channel_named", "channel_parameters", "loop_field", "loop_key", "loop_nested", "loop_chain":
		for _, path := range result.Paths {
			require.Equal(t, basetypes.ValueProofCandidate, path.ValueProof, "uncertain path must remain candidate: %s", sample.Name)
		}
	}
}
