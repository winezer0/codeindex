package toolscontract

import (
	"fmt"
	"strings"
)

// CoverageIdentity identifies relation semantics without retaining every call location.
// Endpoints belong to the ordered path; provenance is compared separately.
func (e EdgeInfo) CoverageIdentity() string {
	var key strings.Builder
	for _, value := range []string{
		string(e.Kind), string(e.TraversalDirection), string(e.CallBoundaryKind), e.CallReceiverMode,
		fmt.Sprint(e.HasArgIndex, ":", e.ArgIndex), fmt.Sprint(e.HasReturnPosition, ":", e.ReturnPosition),
		e.FrameworkBindingKind, e.FrameworkSourceContractID, e.FrameworkTargetCallableID,
		e.FrameworkTargetValueID, fmt.Sprint(e.HasFrameworkTargetSlot, ":", e.FrameworkTargetSlot),
		e.FrameworkDispatchID, string(e.TargetRelation), e.DynamicMechanism, e.DynamicExpression,
		e.DynamicKey, e.DynamicKeyKind, e.DynamicReceiver,
	} {
		fmt.Fprintf(&key, "%d:%s", len(value), value)
	}
	return key.String()
}
