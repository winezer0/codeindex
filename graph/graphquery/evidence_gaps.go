package graphquery

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Stable evidence-gap codes shared by FlowData, FlowTaint and WebUI
// consumers. A gap is an explicit limitation of the value proof; it is never
// a confidence score and must not be promoted to verified evidence.
const (
	GapSourceBindingMissing         = "source_binding_missing"
	GapSinkBindingMissing           = "sink_binding_missing"
	GapCallSiteMissing              = "callsite_missing"
	GapCallSiteConflict             = "callsite_conflict"
	GapSlotConflict                 = "slot_conflict"
	GapScopeConflict                = "scope_conflict"
	GapInvalidRouteBinding          = "invalid_route_binding"
	GapAsyncContextUnsupported      = "async_context_unsupported"
	GapCallbackContextUnsupported   = "callback_context_unsupported"
	GapMemoryBindingMissing         = "missing_memory_binding"
	GapAccessValueFlowUnproven      = basetypes.GapAccessValueFlowUnproven
	GapFieldBindingMissing          = "missing_field_binding"
	GapContainerBindingMissing      = "missing_container_binding"
	GapCallerMissing                = "caller_missing"
	GapCandidateScopeUnresolved     = "candidate_scope_unresolved"
	GapCandidateDiscoveryIncomplete = "candidate_discovery_incomplete"
	GapMissingValueFlow             = "missing_value_flow"
	GapMissingReturnBinding         = "missing_return_binding"
)

var knownEvidenceGapCodes = map[string]struct{}{
	GapSourceBindingMissing: {}, GapSinkBindingMissing: {}, GapCallSiteMissing: {},
	GapCallSiteConflict: {}, GapSlotConflict: {}, GapScopeConflict: {},
	GapInvalidRouteBinding: {}, GapAsyncContextUnsupported: {},
	GapCallbackContextUnsupported: {}, GapMemoryBindingMissing: {}, GapAccessValueFlowUnproven: {},
	GapFieldBindingMissing: {}, GapContainerBindingMissing: {}, GapCallerMissing: {},
	GapCandidateScopeUnresolved: {}, GapNoPath: {},
	GapCandidateDiscoveryIncomplete: {},
}

// IsEvidenceGapCode reports whether code belongs to the stable graph evidence
// contract. Unknown producer-specific codes remain valid transport values but
// can be flagged by callers for compatibility diagnostics.
func IsEvidenceGapCode(code string) bool {
	_, ok := knownEvidenceGapCodes[strings.TrimSpace(code)]
	return ok
}

// IsBindingGapCode reports gaps that prevent a path from being verified.
func IsBindingGapCode(code string) bool {
	switch strings.TrimSpace(code) {
	case GapSourceBindingMissing, GapSinkBindingMissing, GapCallSiteMissing,
		GapCallSiteConflict, GapSlotConflict, GapScopeConflict,
		GapInvalidRouteBinding, GapAsyncContextUnsupported,
		GapCallbackContextUnsupported, GapMemoryBindingMissing, GapAccessValueFlowUnproven,
		GapFieldBindingMissing, GapContainerBindingMissing, GapCallerMissing,
		GapCandidateScopeUnresolved:
		return true
	default:
		return false
	}
}
