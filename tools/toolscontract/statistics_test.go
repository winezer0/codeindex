package toolscontract

import (
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestStatisticsNodeKindMetadata preserves unknown kinds and stable empty collections.
func TestStatisticsNodeKindMetadata(t *testing.T) {
	var absent *GraphStats
	absent.SetNodeKindMetadata()
	for _, test := range []struct {
		name    string
		kinds   map[string]int
		unknown []string
	}{
		{name: "empty", unknown: []string{}},
		{name: "known", kinds: map[string]int{string(basetypes.KindFunction): 2}, unknown: []string{}},
		{name: "unknown", kinds: map[string]int{"z": 2, "a": 1}, unknown: []string{"a", "z"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			stats := GraphStats{NodeKinds: test.kinds}
			stats.SetNodeKindMetadata()
			if stats.NodeKinds == nil || stats.Languages == nil || stats.ObservedNodeKindCount != len(test.kinds) || !reflect.DeepEqual(stats.UnknownNodeKinds, test.unknown) {
				t.Fatalf("statistics=%+v", stats)
			}
		})
	}
}
