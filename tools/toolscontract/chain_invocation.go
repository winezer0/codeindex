package toolscontract

import (
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
)

// InvocationTransition preserves explicit await and launch boundaries without rewriting evidence.
// Unproven callback execution and unsupported spawn modes remain unknown.
func (edge EdgeInfo) InvocationTransition() chainfuncsflow.Transition {
	if edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeSpawns {
		return ""
	}
	for _, key := range []string{basetypes.MetaQueryCallbackContext, basetypes.MetaAsyncCallbackInvocation} {
		if value, present := edge.Meta[key]; present {
			flag, valid := value.(bool)
			if !valid || flag {
				return ""
			}
		}
	}
	awaitedValue, hasAwaited := edge.Meta[basetypes.MetaCallResultAwaited]
	awaited, validAwaited := awaitedValue.(bool)
	if hasAwaited && !validAwaited {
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
		if awaited {
			return ""
		}
		if mode == basetypes.MetaModeGoroutine && (usage == "" || usage == basetypes.ReturnUsageGoroutine) {
			return chainfuncsflow.TransitionSpawn
		}
		return ""
	}
	if usage == basetypes.ReturnUsageGoroutine {
		if awaited {
			return ""
		}
		if mode == "" || mode == basetypes.MetaModeGoroutine {
			return chainfuncsflow.TransitionSpawn
		}
		return ""
	}
	if mode == basetypes.MetaModeGoroutine {
		return ""
	}
	if hasMode && mode != "" && mode != basetypes.MetaModeSync {
		return ""
	}
	if awaited {
		return chainfuncsflow.TransitionAwait
	}
	return chainfuncsflow.TransitionCall
}

// InvocationTransitionForCallable adds authoritative target execution facts without changing edge evidence.
// Calling a deferred async definition creates an object; it does not prove entry into its body.
func (edge EdgeInfo) InvocationTransitionForCallable(meta map[string]any) chainfuncsflow.Transition {
	transition := edge.InvocationTransition()
	if transition != chainfuncsflow.TransitionCall {
		return transition
	}
	value, present := meta[basetypes.MetaCallableExecution]
	if !present {
		return transition
	}
	switch value {
	case basetypes.CallableAsyncEager:
		return chainfuncsflow.TransitionAsyncCall
	case basetypes.CallableAsyncDeferred:
		return ""
	default:
		return ""
	}
}
