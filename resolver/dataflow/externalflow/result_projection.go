package externalflow

import "github.com/winezer0/parser/basetypes"

// actualResultProjection requires an explicitly observed unique slot-zero projection of this invocation.
func actualResultProjection(invocation Invocation, projection string) bool {
	if projection == "" {
		return true
	}
	count := 0
	for _, result := range invocation.Results {
		fact := basetypes.DataflowFactFromEdge(result)
		if !fact.HasReturnIndex || fact.ReturnIndex != 0 {
			continue
		}
		if result.Kind != basetypes.EdgeReturnsTo || !basetypes.ContentResultProjectionSatisfied(projection, fact.CallResultAwaited, fact.CallResultSucceeded) {
			return false
		}
		count++
	}
	return count == 1
}
