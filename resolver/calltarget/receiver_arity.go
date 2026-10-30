package calltarget

import "github.com/winezer0/parser/basetypes"

// receiverInvocationArity accounts for an explicit instance receiver without changing static descriptors.
func receiverInvocationArity(edge *basetypes.Edge, candidate *basetypes.Node, arity basetypes.ArityRange) basetypes.ArityRange {
	if edge.Meta[basetypes.MetaCallReceiverMode] != basetypes.CallReceiverExplicit || candidate.Meta[basetypes.MetaReceiverBinding] != basetypes.CallReceiverBound {
		return arity
	}
	arity.Min++
	if arity.Max != nil {
		maximum := *arity.Max + 1
		arity.Max = &maximum
	}
	return arity
}
