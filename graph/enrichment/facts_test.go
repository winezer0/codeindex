package enrichment

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// TestEnhancementFactsRetainDuplicateNodeDiagnostics prevents sequential publications from erasing prior gaps.
func TestEnhancementFactsRetainDuplicateNodeDiagnostics(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		name := "retained gaps"
		if corrupt {
			name = "corrupt prior diagnostics"
		}
		t.Run(name, func(t *testing.T) {
			prior := &basetypes.Node{ID: "node", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{basetypes.GapValueDefinitionMissing}}}
			if corrupt {
				prior.Meta[basetypes.MetaValueFlowDiagnostics] = "invalid"
			}
			previous := &graphquery.EnrichedFactSet{Revision: "revision", Nodes: []*basetypes.Node{prior}}
			incoming := &graphquery.EnrichedFactSet{Revision: "revision", Nodes: []*basetypes.Node{{ID: "node", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{graphquery.GapSourceBindingMissing}}}}}
			merged, err := mergeFacts(previous, incoming)
			if corrupt {
				if err == nil || merged != nil {
					t.Fatalf("corrupt facts accepted: %+v %v", merged, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := []string{graphquery.GapSourceBindingMissing, basetypes.GapValueDefinitionMissing}
			if len(merged.Nodes) != 1 || !reflect.DeepEqual(basetypes.ValueFlowGapCodes(merged.Nodes[0]), want) {
				t.Fatalf("gaps lost: %+v", merged.Nodes)
			}
			if !reflect.DeepEqual(basetypes.ValueFlowGapCodes(previous.Nodes[0]), []string{basetypes.GapValueDefinitionMissing}) || !reflect.DeepEqual(basetypes.ValueFlowGapCodes(incoming.Nodes[0]), []string{graphquery.GapSourceBindingMissing}) {
				t.Fatal("merge mutated input facts")
			}
		})
	}
}
