package graphquery

import "testing"

// TestNativeEvidenceGapClassification preserves known limitations without swallowing future codes.
func TestNativeEvidenceGapClassification(t *testing.T) {
	for _, code := range []string{GapSourceBindingMissing, GapSinkBindingMissing, GapCallSiteMissing, GapCallSiteConflict, GapSlotConflict, GapScopeConflict, GapInvalidRouteBinding, GapAsyncContextUnsupported, GapCallbackContextUnsupported, GapMemoryBindingMissing, GapAccessValueFlowUnproven, GapFieldBindingMissing, GapContainerBindingMissing, GapCallerMissing, GapCandidateScopeUnresolved} {
		if !IsEvidenceGapCode(code) || !IsBindingGapCode(code) {
			t.Fatalf("binding gap %q was not classified", code)
		}
	}
	for _, code := range []string{GapNoPath, GapCandidateDiscoveryIncomplete} {
		if !IsEvidenceGapCode(code) || IsBindingGapCode(code) {
			t.Fatalf("non-binding gap %q was reclassified", code)
		}
	}
	for _, code := range []string{"producer-specific", GapMissingValueFlow, GapMissingReturnBinding} {
		if IsEvidenceGapCode(code) || IsBindingGapCode(code) {
			t.Fatalf("unknown code %q was treated as a known fact", code)
		}
	}
}
