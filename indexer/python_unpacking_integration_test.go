package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestPythonUnpackingWritesPersistThroughIndexing checks Phase 1–3 field direction.
func TestPythonUnpackingWritesPersistThroughIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.py", name: "update", kind: basetypes.KindMethod})
	writes := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.py" || edge.Line != 11 || edge.From != owner.ID {
			continue
		}
		if edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != "left" && target.Name != "right" {
			continue
		}
		if edge.Kind != basetypes.EdgeWrites {
			t.Errorf("%s has unexpected %s edge", target.Name, edge.Kind)
		}
		columns := map[string]int{"left": 9, "right": 20}
		if edge.SourceCol != columns[target.Name] {
			t.Errorf("%s source column=%d, want %d", target.Name, edge.SourceCol, columns[target.Name])
		}
		writes[target.Name]++
	}
	if writes["left"] != 1 || writes["right"] != 1 {
		t.Errorf("field writes=%v, want one per field", writes)
	}
}

// TestPythonNestedArgumentOwnerPersists checks one callable owns the argument.
func TestPythonNestedArgumentOwnerPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	inner := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.py", name: "inner", kind: basetypes.KindFunction})
	count := 0
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.SourceFile != "Flow.py" || edge.Line != 16 {
			continue
		}
		count++
		if edge.SourceCol != 9 || edge.Meta[basetypes.MetaCallerCallable] != inner.ID || edge.Meta[basetypes.MetaArgIndex] != 1 {
			t.Errorf("nested argument=%#v, want inner owner and slot 1", edge)
		}
	}
	if count != 1 {
		t.Errorf("nested arguments=%d, want 1", count)
	}
}

// TestPythonSameLineLambdaFieldsPersist checks distinct closure owners in Phase 1–3.
func TestPythonSameLineLambdaFieldsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	closureByCol := map[int]string{}
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindClosure && node.StartLine == 22 {
			closureByCol[node.StartCol] = node.ID
		}
	}
	if len(closureByCol) != 2 {
		t.Fatalf("same-line closures=%v, want two", closureByCol)
	}
	firstCol, secondCol := 0, 0
	for col := range closureByCol {
		if firstCol == 0 || col < firstCol {
			secondCol = firstCol
			firstCol = col
		} else {
			secondCol = col
		}
	}
	wantOwner := map[string]string{"first": closureByCol[firstCol], "second": closureByCol[secondCol]}
	seen := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReads || edge.SourceFile != "Flow.py" || edge.Line != 22 {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if wantOwner[target.Name] == "" {
			continue
		}
		if edge.From != wantOwner[target.Name] || target.TypeName != "LambdaBox" || edge.SourceCol == 0 {
			t.Errorf("%s read=%#v target=%#v", target.Name, edge, target)
		}
		seen[target.Name]++
	}
	if seen["first"] != 1 || seen["second"] != 1 {
		t.Errorf("lambda reads=%v, want one per owner", seen)
	}
}

// TestPythonLambdaCallsPersistWithClosureOwners checks Phase 1–3 call and argument owners.
func TestPythonLambdaCallsPersistWithClosureOwners(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	closureByCol := map[int]string{}
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindClosure && node.StartLine == 31 {
			closureByCol[node.StartCol] = node.ID
		}
	}
	if len(closureByCol) != 2 {
		t.Fatalf("closures=%v", closureByCol)
	}
	want := map[int]int{22: 12, 49: 39}
	counts := map[basetypes.EdgeKind]map[int]int{basetypes.EdgeCalls: {}, basetypes.EdgeArgOf: {}}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.py" || edge.Line != 31 {
			continue
		}
		if edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		closureCol := want[edge.SourceCol]
		if closureCol == 0 {
			t.Errorf("unexpected call column: %#v", edge)
			continue
		}
		counts[edge.Kind][closureCol]++
		if edge.Kind == basetypes.EdgeCalls && edge.From != closureByCol[closureCol] {
			t.Errorf("call owner=%q, want closure at %d", edge.From, closureCol)
		}
		if edge.Kind == basetypes.EdgeArgOf && (edge.Meta[basetypes.MetaCallerCallable] != closureByCol[closureCol] || edge.Meta[basetypes.MetaArgIndex] != 1) {
			t.Errorf("argument=%#v", edge)
		}
	}
	for _, col := range []int{12, 39} {
		if counts[basetypes.EdgeCalls][col] != 1 || counts[basetypes.EdgeArgOf][col] != 1 {
			t.Errorf("closure %d facts=%v", col, counts)
		}
	}
}
