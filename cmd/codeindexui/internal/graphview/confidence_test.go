package graphview

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestProjectGraphEdgeDerivesConfidenceForWebUI(t *testing.T) {
	view := ProjectEdge(&Relation{Origin: basetypes.OriginASTInferred})
	if view == nil || view.Confidence != basetypes.OriginScore(basetypes.OriginASTInferred) || view.ConfidenceSource != toolscontract.ConfidenceSourceOriginPolicy {
		t.Fatalf("projected edge = %+v, want derived confidence evidence", view)
	}
	payload, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"origin":"ast_inferred"`, `"confidence":0.7`, `"confidence_source":"origin_policy"`} {
		if !strings.Contains(string(payload), field) {
			t.Fatalf("projected edge JSON missing %s: %s", field, payload)
		}
	}
}
