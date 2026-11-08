package queryprojection

import (
	"slices"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TruncationFromNative preserves every native work-boundary diagnostic with detached reasons.
func TruncationFromNative(value graphquery.Truncation) toolscontract.QueryTruncation {
	return toolscontract.QueryTruncation{Truncated: value.Truncated, Reasons: slices.Clone(value.Reasons), ScannedNodes: value.ScannedNodes, ScannedEdges: value.ScannedEdges, Depth: value.Depth}
}
