package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptLogicalReturnIndexesSources checks both logical return alternatives.
func TestTypeScriptLogicalReturnIndexesSources(t *testing.T) {
	graph, _, result := IndexVulnDemoFixture(t, "typescript-logical-return", DefaultConfig())
	want := map[string]basetypes.EdgeKind{
		"first->chooseCalls":     basetypes.EdgeReturnsTo,
		"second->chooseCalls":    basetypes.EdgeReturnsTo,
		"second->choose":         basetypes.EdgeReturnsTo,
		"input->choose":          basetypes.EdgeValueFlow,
		"input->chooseWrapped":   basetypes.EdgeValueFlow,
		"second->chooseWrapped":  basetypes.EdgeReturnsTo,
		"second->chooseSequence": basetypes.EdgeReturnsTo,
		"second->selected":       basetypes.EdgeReturnsTo,
	}
	found := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "LogicalReturns.ts" {
			continue
		}
		from := basetypes.ToNodeFromID(edge.From)
		to := basetypes.ToNodeFromID(edge.To)
		key := from.Name + "->" + to.Name
		if from.Name == "first" && (to.Name == "chooseSequence" || to.Name == "selected") && (edge.Kind == basetypes.EdgeReturnsTo || edge.Kind == basetypes.EdgeValueFlow) {
			t.Fatalf("discarded first() persisted as a sequence value: %v", edge)
		}
		kind, ok := want[key]
		if !ok {
			continue
		}
		if edge.Kind == kind {
			found[key] = true
		}
	}
	for _, fact := range result.UnresolvedDataflowEvidence {
		if fact.SourceFile != "LogicalReturns.ts" {
			continue
		}
		from := basetypes.ToNodeFromID(fact.SourceKey)
		to := basetypes.ToNodeFromID(fact.TargetID)
		key := from.Name + "->" + to.Name
		if from.Name == "first" && (to.Name == "chooseSequence" || to.Name == "selected") && (fact.Kind == basetypes.EdgeReturnsTo || fact.Kind == basetypes.EdgeValueFlow) {
			t.Fatalf("discarded first() retained as pending sequence value: %v", fact)
		}
		if kind, ok := want[key]; ok && fact.Kind == kind {
			found[key] = true
		}
	}
	for key := range want {
		if !found[key] {
			t.Errorf("missing indexed logical return %s; pending=%v", key, result.UnresolvedDataflowEvidence)
		}
	}
}
