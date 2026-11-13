package flowhttp

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func TestFlowPathSerializesDerivedEdgeConfidence(t *testing.T) {
	payload, err := json.Marshal(flowPath{
		Edges:      []*graphview.Relation{{From: "a", To: "b", Kind: "calls", Origin: basetypes.OriginASTResolved}},
		Confidence: basetypes.OriginScore(basetypes.OriginASTResolved), ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"confidence":0.9`, `"confidence_source":"origin_policy"`} {
		if !strings.Contains(string(payload), field) {
			t.Fatalf("flow path JSON missing %s: %s", field, payload)
		}
	}
}

func TestFlowEvidenceUsesMinimumEdgeConfidence(t *testing.T) {
	confidence, state := flowEvidence([]*graphview.Relation{
		{Origin: basetypes.OriginASTResolved, State: querypolicy.StateResolved},
		{Origin: basetypes.OriginSpeculative, State: querypolicy.StatePotential},
	})
	if confidence != basetypes.OriginScore(basetypes.OriginSpeculative) || state != querypolicy.StatePotential {
		t.Fatalf("flow evidence = %v, %v", confidence, state)
	}
}

func TestRequestConfidenceFilterParsesAndDeduplicatesPolicy(t *testing.T) {
	request := httptest.NewRequest("GET", "/api/codegraph/flow/callers?origins=ast_resolved,ast_inferred&states=potential,potential", nil)
	filter, err := requestConfidenceFilter(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(filter.Origins) != 2 || len(filter.States) != 1 || filter.States[0] != querypolicy.StatePotential {
		t.Fatalf("confidence filter = %#v", filter)
	}
}

func TestRequestConfidenceFilterRejectsUnknownSelectors(t *testing.T) {
	tests := []string{
		"/api/codegraph/flow/callers?origins=unsupported",
		"/api/codegraph/flow/callers?states=invalid",
	}
	for _, target := range tests {
		request := httptest.NewRequest("GET", target, nil)
		if _, err := requestConfidenceFilter(request); err == nil {
			t.Errorf("requestConfidenceFilter(%q) accepted an unknown selector", target)
		}
	}
}
