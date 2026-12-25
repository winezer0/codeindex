package toolscontract

import (
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
)

// InvocationTransition reconciles proven goroutine representations without rewriting evidence.
// Other spawn modes remain unknown; synchronous calls never share the asynchronous flow key.
func (edge EdgeInfo) InvocationTransition() chainfuncsflow.Transition {
	if edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeSpawns {
		return ""
	}
	modeValue, hasMode := edge.Meta[basetypes.MetaMode]
	mode, validMode := modeValue.(string)
	usageValue, hasUsage := edge.Meta[basetypes.MetaReturnUsage]
	usage, validUsage := usageValue.(string)
	if hasMode && !validMode || hasUsage && !validUsage {
		return ""
	}
	if edge.Kind == basetypes.EdgeSpawns {
		if mode == basetypes.MetaModeGoroutine && (usage == "" || usage == basetypes.ReturnUsageGoroutine) {
			return chainfuncsflow.TransitionSpawn
		}
		return ""
	}
	if usage == basetypes.ReturnUsageGoroutine {
		if mode == "" || mode == basetypes.MetaModeGoroutine {
			return chainfuncsflow.TransitionSpawn
		}
		return ""
	}
	if mode == basetypes.MetaModeGoroutine {
		return ""
	}
	return chainfuncsflow.TransitionCall
}
