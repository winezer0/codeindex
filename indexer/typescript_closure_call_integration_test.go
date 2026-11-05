package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

// TestTypeScriptClosureCallsPersist checks callable ownership after Phase 1–3.
func TestTypeScriptClosureCallsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var outerID, compactID, line3Closure, line6Closure string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "ClosureCalls.ts") {
			continue
		}
		switch {
		case node.Kind == basetypes.KindFunction && node.Name == "outer":
			outerID = node.ID
		case node.Kind == basetypes.KindFunction && node.Name == "compact":
			compactID = node.ID
		case node.Kind == basetypes.KindClosure && node.StartLine == 3:
			line3Closure = node.ID
		case node.Kind == basetypes.KindClosure && node.StartLine == 6:
			line6Closure = node.ID
		}
	}
	if outerID == "" || compactID == "" || line3Closure == "" || line6Closure == "" {
		t.Fatalf("missing callable owners: outer=%q compact=%q closures=%q,%q", outerID, compactID, line3Closure, line6Closure)
	}
	want := map[int]string{3: line3Closure, 4: outerID}
	line6 := map[int]string{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "ClosureCalls.ts") || basetypes.ToNodeFromID(edge.To).Name != "sink" {
			continue
		}
		if edge.Line == 6 {
			line6[edge.SourceCol] = edge.From
			continue
		}
		if expected, ok := want[edge.Line]; ok {
			if edge.From != expected {
				t.Fatalf("line %d call owner=%q, want %q", edge.Line, edge.From, expected)
			}
			delete(want, edge.Line)
		}
	}
	if len(want) != 0 || len(line6) != 2 {
		t.Fatalf("missing persisted calls: remaining=%v line6=%v", want, line6)
	}
	var inner, outer bool
	for _, owner := range line6 {
		inner = inner || owner == line6Closure
		outer = outer || owner == compactID
	}
	if !inner || !outer {
		t.Fatalf("same-line callable owners=%v", line6)
	}
}

// TestTypeScriptCapturedFieldFlowPersists checks closure and outer field sources after indexing.
func TestTypeScriptCapturedFieldFlowPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var fieldID, outerID, closureID, parameterID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "ClosureCalls.ts") {
			continue
		}
		switch {
		case node.Kind == basetypes.KindField && node.Name == "value" && node.TypeName == "Box":
			fieldID = node.ID
		case node.Kind == basetypes.KindFunction && node.Name == "fieldFlow":
			outerID = node.ID
		case node.Kind == basetypes.KindClosure && node.StartLine == 8:
			closureID = node.ID
		case node.Kind == basetypes.KindParam && node.Name == "b" && node.StartLine == 8:
			parameterID = node.ID
		}
	}
	if fieldID == "" || outerID == "" || closureID == "" || parameterID == "" {
		t.Fatalf("missing endpoints: field=%q outer=%q closure=%q", fieldID, outerID, closureID)
	}
	reads := map[int]string{}
	var argCols map[int]bool = make(map[int]bool)
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		nodes[node.ID] = node
	}
	var arguments []*basetypes.Node
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "ClosureCalls.ts") || edge.Line != 8 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && edge.To == fieldID {
			reads[edge.SourceCol] = edge.From
		}
		if value := nodes[edge.From]; edge.Kind == basetypes.EdgeArgOf && value != nil && value.Meta[basetypes.MetaContainerKey] == (basetypes.ValueKey{Kind: basetypes.ValueKeyString, Value: "value"}).Identity() {
			argCols[edge.SourceCol] = true
			arguments = append(arguments, value)
		}
	}
	if len(reads) != 2 || len(argCols) != 2 {
		t.Fatalf("field reads=%v arg_of sites=%v", reads, argCols)
	}
	for _, value := range arguments {
		if value.Kind != basetypes.KindLocal || value.StartLine != 8 || value.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessRead || value.Meta[basetypes.MetaCallerCallable] != reads[value.StartCol] || value.Meta[basetypes.MetaMemoryLocation] != parameterID {
			t.Fatalf("argument source does not match its exact field read: %#v", value)
		}
	}
	var inner, outer bool
	for _, owner := range reads {
		inner = inner || owner == closureID
		outer = outer || owner == outerID
	}
	if !inner || !outer {
		t.Fatalf("field read owners=%v", reads)
	}
}

// TestTypeScriptShadowedImportCallsPersist checks module targets after Phase 1–3.
func TestTypeScriptShadowedImportCallsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seen := map[int]int{}
	var importedBoxID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindType && node.Name == "Box" && strings.HasSuffix(node.FilePath, "lib.ts") {
			importedBoxID = node.ID
		}
	}
	if importedBoxID == "" {
		t.Fatal("missing imported Box")
	}
	var importedInstantiation bool
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeInstantiates && strings.HasSuffix(edge.SourceFile, "ImportShadow.ts") {
			if edge.Line == 4 {
				t.Errorf("shadowed constructor borrowed type: %#v", edge)
			}
			if edge.Line == 6 {
				if edge.To != importedBoxID {
					t.Errorf("imported constructor target=%q, want %q", edge.To, importedBoxID)
				}
				importedInstantiation = true
			}
		}
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "ImportShadow.ts") || (edge.Line != 4 && edge.Line != 6) {
			continue
		}
		seen[edge.Line]++
		target := basetypes.ToNodeFromID(edge.To)
		if edge.Line == 4 && target.PkgName != "" {
			t.Errorf("shadowed target retains module: %#v", target)
		}
		if edge.Line == 6 && target.PkgName == "" {
			t.Errorf("visible import lost module: %#v", target)
		}
	}
	if seen[4] < 2 || seen[6] < 1 || !importedInstantiation {
		t.Fatalf("persisted call counts=%v imported instantiation=%v", seen, importedInstantiation)
	}
}

// TestTypeScriptNamedFunctionSelfBindingPersists checks local and imported calls.
func TestTypeScriptNamedFunctionSelfBindingPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "NamedFunctionShadow.ts") {
			continue
		}
		if edge.Line != 3 && edge.Line != 4 {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Method != "run" {
			continue
		}
		if edge.Line == 3 && target.PkgName != "" {
			t.Fatalf("named function self binding borrowed import: %#v", target)
		}
		if edge.Line == 4 && target.PkgName != "./lib" {
			t.Fatalf("outer import target=%#v", target)
		}
		seen[edge.Line] = true
	}
	if !seen[3] || !seen[4] {
		t.Fatalf("missing indexed calls: %v", seen)
	}
}

// TestTypeScriptClassSelfAndBlockBindingsPersist checks class name visibility.
func TestTypeScriptClassSelfAndBlockBindingsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[int]string{3: "", 4: "./lib", 5: "", 6: "./lib"}
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "NamedClassShadow.ts") {
			continue
		}
		if _, ok := want[edge.Line]; !ok {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Method != "run" {
			continue
		}
		if target.PkgName != want[edge.Line] {
			t.Fatalf("line %d import target=%#v, want package %q", edge.Line, target, want[edge.Line])
		}
		seen[edge.Line] = true
	}
	for line := range want {
		if !seen[line] {
			t.Fatalf("missing class/import call on line %d", line)
		}
	}
}

// TestTypeScriptRepeatedWebSocketAndConfigFactsPersist checks distinct owners.
func TestTypeScriptRepeatedWebSocketAndConfigFactsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	owners := map[string]string{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && strings.HasSuffix(node.FilePath, "Occurrence.ts") && node.Kind == basetypes.KindFunction {
			owners[node.Name] = node.ID
		}
	}
	ws := map[int]string{}
	config := map[int]string{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "Occurrence.ts") {
			continue
		}
		if edge.Kind == basetypes.EdgeEmits {
			ws[edge.Line] = edge.From
		}
		if edge.Kind == basetypes.EdgeReadsConfig {
			config[edge.Line] = edge.From
		}
	}
	if ws[1] != owners["first"] || ws[2] != owners["second"] || config[1] != owners["first"] || config[2] != owners["second"] {
		t.Fatalf("owners=%v ws=%v config=%v", owners, ws, config)
	}
}

// TestTypeScriptNestControllerPathsPersist checks class scoped route prefixes.
func TestTypeScriptNestControllerPathsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	paths := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "NestRoutes.ts") || node.Kind != basetypes.KindEvent {
			continue
		}
		if path, ok := node.Meta[basetypes.MetaPath].(string); ok {
			paths[path] = true
		}
	}
	if !paths["/alpha/one"] || !paths["/beta/two"] || paths["/alpha/two"] || paths["/beta/one"] {
		t.Fatalf("persisted routes=%v", paths)
	}
}

// TestTypeScriptObjectArrowShapePersists checks callable arity and parameter facts.
func TestTypeScriptObjectArrowShapePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var functionID, parameterID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "ObjectArrow.ts") {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "run" {
			functionID = node.ID
			if node.ArgCount == nil || !node.ArgCount.Contains(1) {
				t.Fatalf("persisted callable arity=%#v", node.ArgCount)
			}
		}
		if node.Kind == basetypes.KindParam && node.Name == "value" {
			parameterID = node.ID
		}
	}
	if functionID == "" || parameterID == "" {
		t.Fatalf("missing callable endpoints: function=%q param=%q", functionID, parameterID)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeParamOf && edge.From == parameterID && edge.To == functionID {
			return
		}
	}
	t.Fatal("missing persisted param_of")
}

// TestTypeScriptCapturedLocalFieldPersists checks a closure-owned field write.
func TestTypeScriptCapturedLocalFieldPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var fieldID, closureID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || !strings.HasSuffix(node.FilePath, "LocalCapture.ts") {
			continue
		}
		if node.Kind == basetypes.KindField && node.Name == "value" && node.TypeName == "Box" {
			fieldID = node.ID
		}
		if node.Kind == basetypes.KindClosure {
			closureID = node.ID
		}
	}
	if fieldID == "" || closureID == "" {
		t.Fatalf("missing closure field endpoints: field=%q closure=%q", fieldID, closureID)
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeWrites && edge.From == closureID && edge.To == fieldID && edge.Line == 2 {
			return
		}
	}
	t.Fatal("missing closure-owned field write")
}

// TestTypeScriptDynamicIdentifierKeyPersists checks unknown and literal evidence.
func TestTypeScriptDynamicIdentifierKeyPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]basetypes.DynamicKeyKind{"key": basetypes.DynamicKeyUnknown, "fixed": basetypes.DynamicKeyLiteral}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "DynamicCall.ts") {
			continue
		}
		fact := dynamicdispatch.FactFromEdge(edge)
		if expected, ok := want[fact.Key]; ok {
			if fact.KeyKind != expected {
				t.Errorf("dynamic key %q kind=%q, want %q", fact.Key, fact.KeyKind, expected)
			}
			delete(want, fact.Key)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing dynamic keys=%v", want)
	}
}
