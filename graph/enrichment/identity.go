package enrichment

import (
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
)

const (
	candidateSetSeparator      = "\x01"
	CapabilityValueFlow        = "value_flow"
	CapabilityReturnBinding    = "return_binding"
	CapabilityMemoryBinding    = "memory_binding"
	CapabilityFieldBinding     = "field_binding"
	CapabilityContainerBinding = "container_binding"
	CapabilityCandidateScope   = "candidate_scope"
	CapabilityCallbackDispatch = "callback_dispatch"
	CapabilityAsyncDispatch    = "async_dispatch"
)

// FullValueFlowUpgradeState is the query-visible outcome of an optional
// value-flow expansion. It deliberately does not imply that a failed upgrade
// proves that no flow exists.
type FullValueFlowUpgradeState string

const (
	FullValueFlowUpgradeStateUpgraded         FullValueFlowUpgradeState = "upgraded"
	FullValueFlowUpgradeStateBudgetExhausted  FullValueFlowUpgradeState = "budget_exhausted"
	FullValueFlowUpgradeStateUnsupported      FullValueFlowUpgradeState = "unsupported_mechanism"
	FullValueFlowUpgradeStateFailed           FullValueFlowUpgradeState = "upgrade_failed"
	FullValueFlowUpgradeStateAlreadyAttempted FullValueFlowUpgradeState = "already_attempted"
)

const (
	FullValueFlowOriginBaseFacts       = "base_facts"
	FullValueFlowOriginRebuiltRevision = "rebuilt_revision"
	FullValueFlowOriginQueryOverlay    = "query_overlay"
)

// FullValueFlowUpgradeStatus is explicit evidence metadata for AI and UI
// consumers. It must accompany enriched facts and never replace base facts.
type FullValueFlowUpgradeStatus struct {
	CandidateKey string                    `json:"candidate_key"`
	Revision     string                    `json:"revision,omitempty"`
	State        FullValueFlowUpgradeState `json:"state"`
	Origin       string                    `json:"origin,omitempty"`
	Capability   string                    `json:"capability,omitempty"`
	Budget       FullValueFlowBudget       `json:"budget"`
	Error        string                    `json:"error,omitempty"`
	GapCodes     []string                  `json:"gap_codes,omitempty"`
}

// FullValueFlowUpgradeStatusProvider exposes bounded upgrade outcomes without
// exposing backend replacement details to query consumers.
type FullValueFlowUpgradeStatusProvider interface {
	FullValueFlowUpgradeStatus([]FullValueFlowCandidate) []FullValueFlowUpgradeStatus
}

// FullValueFlowUpgradeStatusSnapshotProvider exposes all recorded outcomes for
// a request-scoped evidence response. It is diagnostic metadata only.
type FullValueFlowUpgradeStatusSnapshotProvider interface {
	FullValueFlowUpgradeStatusSnapshot() []FullValueFlowUpgradeStatus
}

// CandidateIdentity returns the stable identity used for coalescing and cache
// ownership. Independent extraction capabilities must not share an identity.
func CandidateIdentity(candidate FullValueFlowCandidate) string {
	return strings.TrimSpace(candidate.FilePath) + "\x00" + strings.TrimSpace(candidate.FunctionID) + "\x00" + candidateCapability(candidate)
}

// candidateCapability applies the same deterministic gap fallback to every identity.
func candidateCapability(candidate FullValueFlowCandidate) string {
	if capability := strings.TrimSpace(candidate.Capability); capability != "" {
		return capability
	}
	if gaps := NormalizeGapCodes(candidate.GapCodes); len(gaps) > 0 {
		return CapabilityForGap(gaps[0])
	}
	return ""
}

// CandidateSetIdentity returns a stable key for a request containing one or
// more candidates. It prevents multi-candidate overlays from sharing an
// empty cache key while preserving NormalizeFullValueFlowCandidates ordering.
func CandidateSetIdentity(candidates []FullValueFlowCandidate) string {
	normalized := NormalizeFullValueFlowCandidates(candidates)
	parts := make([]string, 0, len(normalized))
	for _, candidate := range normalized {
		identity := CandidateIdentity(candidate)
		parts = append(parts, identity)
	}
	return strings.Join(parts, candidateSetSeparator)
}

// UpgradeIdentity combines the candidate, revision, capability, and budget
// contract used to coalesce one bounded upgrade attempt.
func UpgradeIdentity(candidate FullValueFlowCandidate, revision string, budget FullValueFlowBudget) string {
	parts := []string{CandidateIdentity(candidate), strings.TrimSpace(revision), strconv.FormatBool(budget.Enabled)}
	values := []int{budget.MaxCandidates, budget.MaxTraversalDepth, budget.MaxTraversalNodes, budget.MaxTraversalEdges, budget.MaxFunctionFanout, budget.MaxValueFlowEdges, budget.MaxFunctionComplexity, budget.MaxLoopDepth}
	for _, value := range values {
		parts = append(parts, strconv.Itoa(value))
	}
	return strings.Join(parts, "\x00")
}

// CapabilityForGap maps the first known gap to a stable upgrade capability.
// Unknown gaps remain explicit and are not silently upgraded.
func CapabilityForGap(gap string) string {
	switch strings.TrimSpace(gap) {
	case graphquery.GapMissingValueFlow, graphquery.GapSourceBindingMissing, graphquery.GapSinkBindingMissing, graphquery.GapAccessValueFlowUnproven:
		return CapabilityValueFlow
	case graphquery.GapMissingReturnBinding, graphquery.GapCallSiteMissing, graphquery.GapCallSiteConflict, graphquery.GapSlotConflict:
		return CapabilityReturnBinding
	case graphquery.GapMemoryBindingMissing, graphquery.GapCallerMissing:
		return CapabilityMemoryBinding
	case graphquery.GapFieldBindingMissing:
		return CapabilityFieldBinding
	case graphquery.GapContainerBindingMissing:
		return CapabilityContainerBinding
	case graphquery.GapCandidateScopeUnresolved:
		return CapabilityCandidateScope
	case graphquery.GapCallbackContextUnsupported:
		return CapabilityCallbackDispatch
	case graphquery.GapAsyncContextUnsupported:
		return CapabilityAsyncDispatch
	default:
		return ""
	}
}
