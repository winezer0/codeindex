package hotspot

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

// SortOptions selects one numeric metric and its ordering direction.
type SortOptions struct {
	By    string
	Order string
}

// NormalizeSort defaults to score descending and rejects unsupported parameters.
func NormalizeSort(by, order string) (SortOptions, error) {
	if by == "" {
		by = toolscontract.HotspotSortScore
	}
	if order == "" {
		order = toolscontract.HotspotSortDescending
	}
	switch by {
	case toolscontract.HotspotSortScore, toolscontract.HotspotSortFanIn, toolscontract.HotspotSortFanOut:
	default:
		return SortOptions{}, fmt.Errorf("%w: sort_by must be score, fan_in or fan_out", toolscontract.ErrInvalidHotspotSort)
	}
	if order != toolscontract.HotspotSortAscending && order != toolscontract.HotspotSortDescending {
		return SortOptions{}, fmt.Errorf("%w: sort_order must be asc or desc", toolscontract.ErrInvalidHotspotSort)
	}
	return SortOptions{By: by, Order: order}, nil
}

// Sort orders the complete candidate set before pagination, with ascending ID ties.
func Sort(items []toolscontract.RiskHotspot, options SortOptions) {
	slices.SortFunc(items, func(left, right toolscontract.RiskHotspot) int {
		comparison := compareMetric(left, right, options.By)
		if comparison == 0 {
			return cmp.Compare(left.Node.ID, right.Node.ID)
		}
		if options.Order == toolscontract.HotspotSortDescending {
			return -comparison
		}
		return comparison
	})
}

// compareMetric preserves integer call counts and unrounded floating scores.
func compareMetric(left, right toolscontract.RiskHotspot, by string) int {
	switch by {
	case toolscontract.HotspotSortFanIn:
		return cmp.Compare(left.FanIn, right.FanIn)
	case toolscontract.HotspotSortFanOut:
		return cmp.Compare(left.FanOut, right.FanOut)
	default:
		return cmp.Compare(left.Score, right.Score)
	}
}
