package graphquery

import (
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// MergeNodeCompleteness keeps the preferred node identity and merges immutable diagnostic evidence.
// It is shared by sequential enhancement publication and base/overlay query projection.
func MergeNodeCompleteness(preferred, additional *basetypes.Node) (*basetypes.Node, error) {
	if preferred == nil {
		preferred, additional = additional, nil
	}
	if preferred == nil {
		return nil, nil
	}
	if _, err := basetypes.ValueFlowDiagnostics(preferred); err != nil {
		return nil, err
	}
	result := cloneEnrichedNode(preferred)
	if additional == nil {
		return result, nil
	}
	diagnostics, err := basetypes.ValueFlowDiagnostics(additional)
	if err != nil {
		return nil, err
	}
	for _, diagnostic := range diagnostics {
		if err := basetypes.AddValueFlowDiagnostic(result, diagnostic); err != nil {
			return nil, err
		}
	}
	codes := append(basetypes.ValueFlowGapCodes(result), basetypes.ValueFlowGapCodes(additional)...)
	if len(codes) > 0 {
		slices.Sort(codes)
		if result.Meta == nil {
			result.Meta = make(map[string]any)
		}
		result.Meta[basetypes.MetaValueFlowGaps] = slices.Compact(codes)
	}
	return result, nil
}
