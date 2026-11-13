package flowhttp

import (
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestFilterFlowPathsClassifications(t *testing.T) {
	paths := []flowPath{
		{Classification: basetypes.ValueProofVerified},
		{Classification: basetypes.ValueProofCandidate},
		{Classification: toolscontract.FlowPathExecutionOnly},
	}
	filtered := filterFlowPathsClassifications(paths, []string{basetypes.ValueProofVerified, basetypes.ValueProofCandidate})
	if len(filtered) != 2 || filtered[0].Classification != basetypes.ValueProofVerified || filtered[1].Classification != basetypes.ValueProofCandidate {
		t.Fatalf("filtered paths = %+v", filtered)
	}
	if got := filterFlowPathsClassifications(paths, nil); len(got) != len(paths) {
		t.Fatalf("empty filter changed paths: %+v", got)
	}
}

func TestNormalizeFlowPathClassificationsDropsUnknownValues(t *testing.T) {
	got := normalizeFlowPathClassifications([]string{basetypes.ValueProofCandidate, basetypes.ValueProofCandidate, "unknown", basetypes.ValueProofVerified, toolscontract.FlowPathExecutionOnly})
	if len(got) != 2 || got[0] != basetypes.ValueProofCandidate || got[1] != basetypes.ValueProofVerified {
		t.Fatalf("normalized classifications = %#v", got)
	}
}
