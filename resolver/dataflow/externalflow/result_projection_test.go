package externalflow

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestActualResultProjection separates awaited execution, successful payloads and uncertain carriers.
func TestActualResultProjection(t *testing.T) {
	for _, projection := range []string{"", basetypes.ContentProjectionAwaited, basetypes.ContentProjectionSuccess, basetypes.ContentProjectionAwaitedSuccess, "unknown"} {
		for _, state := range []string{"missing", "pending", "awaited", "success", "both", "multiple", "other slot"} {
			t.Run(projection+"/"+state, func(t *testing.T) {
				result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaReturnPosition: 0,
					basetypes.MetaCallResultAwaited: state == "awaited" || state == "both", basetypes.MetaCallResultSucceeded: state == "success" || state == "both"}}
				invocation := Invocation{Results: []*basetypes.Edge{result}}
				switch state {
				case "missing":
					invocation.Results = nil
				case "multiple":
					invocation.Results = append(invocation.Results, result)
				case "other slot":
					result.Meta[basetypes.MetaReturnPosition] = 1
				}
				want := projection == "" || projection == basetypes.ContentProjectionAwaited && (state == "awaited" || state == "both") ||
					projection == basetypes.ContentProjectionSuccess && (state == "success" || state == "both") || projection == basetypes.ContentProjectionAwaitedSuccess && state == "both"
				require.Equal(t, want, actualResultProjection(invocation, projection))
			})
		}
	}
}
