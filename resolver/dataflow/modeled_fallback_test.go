package dataflow

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestModeledFallbackProvenance preserves executed effects without promoting incomplete returns or crossing invocation slots.
func TestModeledFallbackProvenance(t *testing.T) {
	for _, name := range []string{"same binding", "different occurrence", "different return", "different source", "no executed model"} {
		t.Run(name, func(t *testing.T) {
			edge := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, From: "receiver", To: "result", SourceFile: "Flow.java", Line: 3, SourceCol: 1,
				Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaReturnPosition: 0}}
			modeled := graph_store.CloneEdge(edge)
			modeled.Meta[basetypes.MetaContentModel], modeled.Meta[basetypes.MetaContentModelVersion] = "executed.effect", 1
			modeled.Meta[basetypes.MetaValueProof] = basetypes.ValueProofVerified
			modeled.Meta[basetypes.MetaIndependentReturn] = true
			modeled.Meta[basetypes.MetaCallableParameterCandidate] = true
			modeled.Meta[basetypes.MetaRefContext] = "callback"
			switch name {
			case "different occurrence":
				modeled.Meta[basetypes.MetaOccurrenceID] = "other"
			case "different return":
				modeled.Meta[basetypes.MetaReturnPosition] = 1
			case "different source":
				modeled.From = "other"
			}
			pass := conservativeCalls{modeled: map[basetypes.EdgeKey]*basetypes.Edge{basetypes.EdgeKeyOf(modeled): modeled}}
			if name == "no executed model" {
				pass.modeled = nil
			}
			pass.retainModeledDependency(edge)
			if name != "same binding" {
				require.Nil(t, edge.Meta[basetypes.MetaContentModel])
				return
			}
			require.Equal(t, "executed.effect", edge.Meta[basetypes.MetaContentModel])
			require.Equal(t, 1, edge.Meta[basetypes.MetaContentModelVersion])
			require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
			require.Equal(t, basetypes.ValueAssumptionOpaqueCall, edge.Meta[basetypes.MetaValueAssumption])
			require.Nil(t, edge.Meta[basetypes.MetaIndependentReturn])
			require.Nil(t, edge.Meta[basetypes.MetaCallableParameterCandidate])
			require.Nil(t, edge.Meta[basetypes.MetaRefContext])
			require.Equal(t, basetypes.ValueProofVerified, modeled.Meta[basetypes.MetaValueProof])
		})
	}
}
