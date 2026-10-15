package indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCppReferenceMethodKeepsChainAfterIndexing checks methods and fields.
func TestCppReferenceMethodKeepsChainAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	owner, field, method, callback := "", "", "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "ReferenceMethod.cpp" {
			continue
		}
		switch {
		case node.Kind == basetypes.KindFunction && node.Name == "readReference":
			owner = node.ID
		case node.Kind == basetypes.KindField && node.Name == "value":
			field = node.ID
		case node.Kind == basetypes.KindMethod && node.Name == "make":
			method = node.ID
		case node.Kind == basetypes.KindField && node.Name == "callback":
			callback = node.ID
		case node.Kind == basetypes.KindMethod && node.Name == "callback":
			t.Error("function pointer field indexed as a method")
		}
	}
	if owner == "" || field == "" || method == "" || callback == "" {
		t.Fatalf("owner=%q field=%q method=%q callback=%q", owner, field, method, callback)
	}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "ReferenceMethod.cpp" && edge.Kind == basetypes.EdgeReads && edge.From == owner && edge.To == field {
			return
		}
	}
	t.Fatal("reference-return chain did not index RefBox.value")
}

// TestCppAutoShadowKeepsUnknownReceiverAfterIndexing checks local shadowing.
func TestCppAutoShadowKeepsUnknownReceiverAfterIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	field := ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) == "AutoShadow.cpp" && node.Kind == basetypes.KindField && node.Name == "value" {
			field = node.ID
		}
	}
	if field == "" {
		t.Fatal("missing ShadowA.value")
	}
	seen := map[int]string{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) == "AutoShadow.cpp" && edge.Kind == basetypes.EdgeReads && edge.Line >= 3 && edge.Line <= 5 {
			seen[edge.Line] = edge.To
		}
	}
	if seen[3] != field || seen[5] != field || seen[4] == field {
		t.Fatalf("indexed reads=%v, want outer ShadowA.value and no inner ShadowA.value", seen)
	}
}

// TestCppNestedFieldFactsSurviveIndexing checks chained reads and writes.
func TestCppNestedFieldFactsSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	fields := map[string]string{}
	caller, method := "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "NestedField.cpp" {
			continue
		}
		if node.Kind == basetypes.KindField {
			fields[node.Name] = node.ID
		}
		if node.Kind == basetypes.KindFunction && node.Name == "callNested" {
			caller = node.ID
		}
		if node.Kind == basetypes.KindMethod && node.Name == "run" {
			method = node.ID
		}
	}
	if fields["next"] == "" || fields["value"] == "" || caller == "" || method == "" {
		t.Fatalf("fields=%v caller=%q method=%q", fields, caller, method)
	}
	reads, writes := map[int]map[string]bool{}, map[string]bool{}
	resolvedCall := false
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "NestedField.cpp" {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && (edge.Line == 3 || edge.Line == 4) {
			if reads[edge.Line] == nil {
				reads[edge.Line] = map[string]bool{}
			}
			reads[edge.Line][edge.To] = true
		}
		if edge.Kind == basetypes.EdgeWrites && edge.Line == 4 {
			writes[edge.To] = true
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 5 && edge.From == caller && edge.To == method {
			resolvedCall = true
		}
	}
	if !reads[3][fields["next"]] || !reads[3][fields["value"]] || len(reads[3]) != 2 ||
		!reads[4][fields["next"]] || len(reads[4]) != 1 || !writes[fields["value"]] || len(writes) != 1 || !resolvedCall {
		t.Fatalf("reads=%v writes=%v resolvedCall=%v, want declared nested facts", reads, writes, resolvedCall)
	}
}

// TestCppNestedMethodFlowSurvivesIndexing checks aligned call, argument, and result facts.
func TestCppNestedMethodFlowSurvivesIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "cpp-flow", DefaultConfig())
	method, item, sendParam, output := "", "", "", ""
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if filepath.Base(node.FilePath) != "NestedField.cpp" {
			continue
		}
		if node.Kind == basetypes.KindMethod && node.Name == "send" {
			method = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "item" && node.StartLine == 6 {
			item = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "item" && node.StartLine == 1 {
			sendParam = node.ID
		}
		if node.Kind == basetypes.KindLocal && node.Name == "output" {
			output = node.ID
		}
	}
	if method == "" || item == "" || sendParam == "" || output == "" {
		t.Fatalf("method=%q item=%q sendParam=%q output=%q", method, item, sendParam, output)
	}
	arguments, returns, ownership := 0, 0, 0
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if filepath.Base(edge.SourceFile) != "NestedField.cpp" {
			continue
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.From == sendParam && edge.To == method {
			ownership++
		}
		if edge.Line != 6 {
			continue
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == item && edge.To == sendParam {
			arguments++
		}
		if edge.Kind == basetypes.EdgeReturnsTo && edge.From == method && edge.To == output {
			returns++
		}
	}
	if arguments != 1 || returns != 1 || ownership != 1 {
		t.Fatalf("arguments=%d returns=%d ownership=%d, want one each", arguments, returns, ownership)
	}
}
