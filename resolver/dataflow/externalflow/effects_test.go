package externalflow

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestModelMetadataPreservesOtherUncertainty prevents a library model from upgrading unrelated candidates.
func TestModelMetadataPreservesOtherUncertainty(t *testing.T) {
	model := &basetypes.ContentModel{ID: "test.content", Version: 1}
	for _, assumption := range []string{"", basetypes.ValueAssumptionOpaqueCall, basetypes.ValueAssumptionOpaqueField, basetypes.ValueAssumptionOpaqueOutput, basetypes.ValueAssumptionOpaqueCallback, "may_alias"} {
		t.Run(assumption, func(t *testing.T) {
			original := map[string]any{basetypes.MetaValueAssumption: assumption, basetypes.MetaCandidate: true, basetypes.MetaValueProof: basetypes.ValueProofCandidate}
			got := modelMetadata(original, model)
			covered := assumption == basetypes.ValueAssumptionOpaqueCall || assumption == basetypes.ValueAssumptionOpaqueField || assumption == basetypes.ValueAssumptionOpaqueOutput
			if (got[basetypes.MetaValueProof] == basetypes.ValueProofVerified) != covered {
				t.Fatalf("unexpected proof for %q: %v", assumption, got)
			}
			if original[basetypes.MetaCandidate] != true || got[basetypes.MetaContentModel] != model.ID {
				t.Fatal("metadata was mutated or model identity was lost")
			}
		})
	}
}
