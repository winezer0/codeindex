package resolver

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestReceiverEvidenceSourcePrefersCanonicalValue(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaReceiverEvidence:   basetypes.ReceiverEvidenceNone,
		basetypes.MetaReceiverTypeSource: basetypes.ReceiverEvidenceExplicitAnnotation,
	}}
	if got := receiverEvidenceSource(edge); got != basetypes.ReceiverEvidenceNone {
		t.Fatalf("canonical evidence = %q, want none", got)
	}
}

func TestReceiverEvidenceNoneDisablesConstraint(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaReceiverType:     "Client",
		basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceNone,
	}}
	if got := receiverConstraintModeOf(edge); got != receiverConstraintInactive {
		t.Fatalf("constraint mode = %d, want inactive", got)
	}
}
