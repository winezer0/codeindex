package calltarget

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

func TestReceiverEvidenceMissingDefaultsToNone(t *testing.T) {
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReceiverType: "Client"}}
	if got := receiverEvidenceSource(edge); got != basetypes.ReceiverEvidenceNone {
		t.Fatalf("missing evidence = %q, want none", got)
	}
	if got := receiverConstraintModeOf(edge); got != receiverConstraintInactive {
		t.Fatalf("missing evidence mode = %d, want inactive", got)
	}
}

func TestReceiverEvidenceCrossFileInterfaceDisablesConstraint(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, PkgName: "demo"}
	iface := &basetypes.Node{ID: "runner", Kind: basetypes.KindInterface, Name: "Runner", PkgName: "demo"}
	ctx := &ResolverContext{
		nodeByID:    map[string]*basetypes.Node{caller.ID: caller},
		nodesByName: map[string][]*basetypes.Node{iface.Name: {iface}},
	}
	edge := &basetypes.Edge{From: caller.ID, Meta: map[string]any{
		basetypes.MetaReceiverType:     "Runner",
		basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped,
	}}
	if got := receiverConstraintModeFor(ctx, edge); got != receiverConstraintInactive {
		t.Fatalf("interface evidence mode = %d, want inactive", got)
	}
}
