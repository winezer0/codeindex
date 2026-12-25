package toolscontract

import (
	"strconv"

	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	"github.com/winezer0/parser/basetypes"
)

// CoverageIdentity identifies relation semantics without retaining every call location.
// Endpoints belong to the ordered path; provenance is compared separately.
func (e EdgeInfo) CoverageIdentity() string {
	key, err := e.identity(true, false)
	if err != nil {
		// An empty identity cannot establish coverage of another evidence record.
		return ""
	}
	return key
}

// OccurrenceCoverageIdentity keeps call occurrences while comparing evidence strength separately.
func (e EdgeInfo) OccurrenceCoverageIdentity() string {
	key, err := e.identity(true, true)
	if err != nil {
		return ""
	}
	return key
}

// EvidenceIdentity preserves every projected binding and rejects invalid private metadata.
func (e EdgeInfo) EvidenceIdentity() (string, error) {
	return e.identity(false, true)
}

// identity maps the query DTO to the shared semantic metadata contract.
func (e EdgeInfo) identity(coverage, keepOccurrence bool) (string, error) {
	callCoverage := coverage && !keepOccurrence && e.Kind == basetypes.EdgeCalls
	meta, err := edgeidentity.Metadata(e.Meta, callCoverage)
	if err != nil {
		return "", err
	}
	candidateEvidence := ""
	if len(e.CandidateEvidence) > 0 {
		candidateEvidence, err = edgeidentity.Metadata(map[string]any{basetypes.MetaCandidateEvidence: e.CandidateEvidence}, false)
		if err != nil {
			return "", err
		}
	}
	parts := []string{
		string(e.Kind), string(e.TraversalDirection), string(e.CallBoundaryKind), e.CallReceiverMode,
		strconv.FormatBool(e.HasArgIndex), strconv.Itoa(e.ArgIndex), strconv.FormatBool(e.HasReturnPosition), strconv.Itoa(e.ReturnPosition),
		e.FrameworkBindingKind, e.FrameworkSourceContractID, e.FrameworkTargetCallableID,
		e.FrameworkTargetValueID, strconv.FormatBool(e.HasFrameworkTargetSlot), strconv.Itoa(e.FrameworkTargetSlot),
		e.FrameworkDispatchID, string(e.TargetRelation), e.DynamicMechanism, e.DynamicExpression,
		e.DynamicKey, e.DynamicKeyKind, e.DynamicReceiver, e.FrameworkRegistrationID, e.FrameworkRuntimeEntryID,
		e.FrameworkBindingStatus, strconv.Itoa(int(e.TargetModuleClass)), strconv.Itoa(int(e.TargetResolutionState)),
		strconv.Itoa(int(e.ResolutionEvidence)), e.Alias, strconv.FormatBool(e.CrossRepo), meta,
		edgeidentity.Sequence(e.CandidateNodeIDs...), candidateEvidence, strconv.Itoa(e.CandidateCount),
	}
	if !callCoverage {
		parts = append(parts, e.SourceFile, strconv.Itoa(e.Line), strconv.Itoa(e.SourceCol), e.CallSiteID, e.OccurrenceID, e.CallerCallable)
	}
	if !coverage {
		parts = append(parts, e.From, e.To, e.Origin, e.ResolutionState, e.CandidateStatus,
			strconv.FormatBool(e.Candidate), strconv.FormatBool(e.Speculative), e.FactOrigin, e.AnalysisRevision, e.FrameworkBindingEvidence)
	}
	return edgeidentity.Sequence(parts...), nil
}
