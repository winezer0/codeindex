package dataflow

import (
	"reflect"

	"github.com/winezer0/parser/basetypes"
)

// conservativeArgumentTarget matches an exact target or a same-callsite resolved target identity.
func conservativeArgumentTarget(call, argument *basetypes.Edge) bool {
	if argument.To == call.To {
		return true
	}
	original, ok := argument.Meta[basetypes.MetaCalleeTarget].(string)
	if !ok || !basetypes.IsUnresolvedTarget(original) {
		return false
	}
	if !basetypes.IsUnresolvedTarget(call.To) {
		return sameCandidateCall(call, argument) && basetypes.UnresolvedCallTargetMatches(original, call.To)
	}
	left, right := basetypes.ToNodeFromID(original), basetypes.ToNodeFromID(call.To)
	if left.NodeKind != basetypes.KindMethod || left.Method == "" || right.Method != left.Method {
		return false
	}
	left.ID, right.ID = "", ""
	left.Name, right.Name = left.SymbolName(), right.SymbolName()
	return reflect.DeepEqual(left, right)
}
