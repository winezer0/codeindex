package traverse

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestOverlayRetainsCandidateUncertainty(t *testing.T) {
	base := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeValueFlow}
	candidate := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Meta: map[string]any{basetypes.MetaCandidate: true}}
	merged := mergeOverlayEdges([]*basetypes.Edge{base}, []*basetypes.Edge{candidate})
	if len(merged) != 1 || merged[0].Meta[basetypes.MetaCandidate] != true {
		t.Fatalf("merged edges: %+v", merged)
	}
	if base.Meta != nil {
		t.Fatal("overlay modified persisted edge")
	}
	merged = mergeOverlayEdges(nil, []*basetypes.Edge{base, candidate})
	if len(merged) != 1 || merged[0].Meta[basetypes.MetaCandidate] != true || base.Meta != nil {
		t.Fatalf("duplicate overlay edges: %+v", merged)
	}
}
