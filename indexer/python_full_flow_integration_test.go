package indexer_test

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
	"github.com/winezer0/parser/pipeline"
)

// pythonSinkParameter finds the sink parameter by its declaration site.
func pythonSinkParameter(t *testing.T, graph graph_store.Store) *basetypes.Node {
	t.Helper()
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindParam && node.Name == "value" && node.StartLine == 1 {
			return node
		}
	}
	t.Fatal("missing sink parameter value at line 1")
	return nil
}

// TestPythonFullOnlyArgPersistsThroughIndexing checks Phase 3 without base flow.
func TestPythonFullOnlyArgPersistsThroughIndexing(t *testing.T) {
	cfg := DefaultConfig()
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.py", name: "run", kind: basetypes.KindFunction})
	sink := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.py", name: "sink", kind: basetypes.KindFunction})
	var param *basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindParam && node.Name == "item" && node.StartLine == 5 {
			param = node
		}
	}
	if param == nil {
		t.Fatal("missing run parameter item at line 5")
	}
	sinkParam := pythonSinkParameter(t, graph)
	calls, args := 0, 0
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Line != 6 || edge.SourceFile != "Flow.py" {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeCalls:
			calls++
			if edge.From != owner.ID || edge.To != sink.ID || edge.SourceCol != 5 {
				t.Errorf("full-only call=%#v, want run to sink at column 5", edge)
			}
		case basetypes.EdgeArgOf:
			args++
			if edge.From != param.ID || edge.To != sinkParam.ID || edge.SourceCol != 5 || edge.Meta[basetypes.MetaArgIndex] != 1 {
				t.Errorf("full-only argument=%#v, want item at slot 1 column 5", edge)
			}
		}
	}
	if calls != 1 || args != 1 {
		t.Errorf("calls/arg_of=%d/%d, want 1/1", calls, args)
	}
}

// TestPythonFullOnlyConditionalArgumentPersists checks both value arms in Phase 1–3.
func TestPythonFullOnlyConditionalArgumentPersists(t *testing.T) {
	cfg := DefaultConfig()
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.py", name: "conditional", kind: basetypes.KindFunction})
	var param *basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindParam && node.Name == "x" && node.StartLine == 26 {
			param = node
		}
	}
	if param == nil {
		t.Fatal("missing conditional parameter x at line 26")
	}
	sinkParam := pythonSinkParameter(t, graph)
	seen := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.SourceFile != "Flow.py" || edge.Line != 27 {
			continue
		}
		if edge.To != sinkParam.ID || edge.SourceCol != 5 || edge.Meta[basetypes.MetaArgIndex] != 1 || edge.Meta[basetypes.MetaCallerCallable] != owner.ID {
			t.Errorf("conditional arg=%#v", edge)
		}
		if edge.From == param.ID {
			seen["x"]++
		} else {
			seen[basetypes.ToNodeFromID(edge.From).Name]++
		}
	}
	for _, name := range []string{"x", "1", "2"} {
		if seen[name] != 1 {
			t.Errorf("source %s count=%d, all=%v", name, seen[name], seen)
		}
	}
	if len(seen) != 3 {
		t.Errorf("unexpected conditional sources=%v", seen)
	}
}

// TestPythonLambdaReturnAndComprehensionPersist checks Phase 1–3 callable flow.
func TestPythonLambdaReturnAndComprehensionPersist(t *testing.T) {
	cfg := DefaultConfig()
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", cfg)
	closureID := ""
	outerParamID := ""
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindClosure && node.StartLine == 40 {
			closureID = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "outer" && node.StartLine == 45 {
			outerParamID = node.ID
		}
	}
	if closureID == "" || outerParamID == "" {
		t.Fatalf("missing closure or parameter: %q %q", closureID, outerParamID)
	}
	returns, args := 0, 0
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.py" {
			continue
		}
		if edge.Kind == basetypes.EdgeValueFlow && edge.Line == 40 && edge.To == closureID && basetypes.ToNodeFromID(edge.From).Name == "x" {
			returns++
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 46 && edge.From == outerParamID && edge.SourceCol == 5 && edge.Meta[basetypes.MetaArgIndex] == 1 {
			args++
		}
	}
	if returns != 1 || args != 1 {
		t.Errorf("lambda return/comprehension arg=%d/%d, want 1/1", returns, args)
	}
}

// TestPythonGeneratorExecutionOwnersPersist checks eager and deferred calls.
func TestPythonGeneratorExecutionOwnersPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	outerID, generatorID, itemID := "", "", ""
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindFunction && node.Name == "generator_owner" {
			outerID = node.ID
		}
		if node.Kind == basetypes.KindClosure && node.StartLine == 54 {
			generatorID = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "item" && node.StartLine == 53 {
			itemID = node.ID
		}
	}
	if outerID == "" || generatorID == "" || itemID == "" {
		t.Fatalf("missing nodes outer=%q generator=%q item=%q", outerID, generatorID, itemID)
	}
	calls := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.py" || edge.Line != 54 {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls {
			name := basetypes.ToNodeFromID(edge.To).Name
			calls[name]++
			want := generatorID
			if name == "generator_source" {
				want = outerID
			}
			if edge.From != want {
				t.Errorf("%s owner=%q, want %q", name, edge.From, want)
			}
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == itemID {
			t.Errorf("generator item borrowed outer parameter: %#v", edge)
		}
	}
	if calls["sink"] != 1 || calls["generator_source"] != 1 {
		t.Errorf("calls=%v", calls)
	}
}

// TestPythonGeneratorCapturedParameterPersists checks canonical Full-only flow.
func TestPythonGeneratorCapturedParameterPersists(t *testing.T) {
	cfg := DefaultConfig()
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", cfg)
	closureID, factorID := "", ""
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindClosure && node.StartLine == 64 {
			closureID = node.ID
		}
		if node.Kind == basetypes.KindParam && node.Name == "factor" && node.StartLine == 63 {
			factorID = node.ID
		}
	}
	if closureID == "" || factorID == "" {
		t.Fatalf("missing generator or factor: %q %q", closureID, factorID)
	}
	sources := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.SourceFile != "Flow.py" || edge.Line != 64 {
			continue
		}
		if edge.Meta[basetypes.MetaCallerCallable] != closureID || edge.Meta[basetypes.MetaArgIndex] != 1 {
			t.Errorf("argument=%#v", edge)
		}
		if edge.From == factorID {
			sources["factor"]++
		} else {
			sources[basetypes.ToNodeFromID(edge.From).Name]++
		}
	}
	if len(sources) != 2 || sources["factor"] != 1 || sources["1"] != 1 {
		t.Errorf("sources=%v", sources)
	}
}

// TestPythonGeneratorCapturedLocalPersists checks the direct local binding in Full-only indexing.
func TestPythonGeneratorCapturedLocalPersists(t *testing.T) {
	cfg := DefaultConfig()
	options := pipeline.FullValueFlowOptions()
	options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	cfg.ParserOptions = options
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", cfg)
	closureID, seedID := "", ""
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindClosure && node.StartLine == 70 {
			closureID = node.ID
		}
		if node.Kind == basetypes.KindLocal && node.Name == "seed" && node.StartLine == 69 {
			seedID = node.ID
		}
	}
	if closureID == "" || seedID == "" {
		t.Fatalf("missing generator or local: %q %q", closureID, seedID)
	}
	sources := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.SourceFile != "Flow.py" || edge.Line != 70 {
			continue
		}
		if edge.Meta[basetypes.MetaCallerCallable] != closureID || edge.Meta[basetypes.MetaArgIndex] != 1 {
			t.Errorf("argument=%#v", edge)
		}
		if edge.From == seedID {
			sources["seed"]++
		} else {
			sources[basetypes.ToNodeFromID(edge.From).Name]++
		}
	}
	if len(sources) != 2 || sources["seed"] != 1 || sources["1"] != 1 {
		t.Errorf("sources=%v", sources)
	}
}

// TestPythonDynamicCallKeyPersists checks Python literal and runtime keys after indexing.
func TestPythonDynamicCallKeyPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	seen := map[int]basetypes.DynamicCallFact{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "Flow.py" || edge.Line < 75 || edge.Line > 76 {
			continue
		}
		if edge.Meta[basetypes.MetaDynamicMechanism] != nil {
			seen[edge.Line] = dynamicdispatch.FactFromEdge(edge)
		}
	}
	if fact := seen[75]; fact.Key != "run" || fact.KeyKind != basetypes.DynamicKeyLiteral || fact.Receiver != "table" {
		t.Errorf("literal dynamic call=%+v", fact)
	}
	if fact := seen[76]; fact.Key != "key" || fact.Receiver != "obj" || fact.Mechanism != basetypes.DynamicMechanismReflection {
		t.Errorf("runtime dynamic call=%+v", fact)
	}
}

// TestPythonSemanticFactsPersist checks async, config, pubsub, and generic facts.
func TestPythonSemanticFactsPersist(t *testing.T) {
	graph, _, indexed := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	owners := map[int]string{}
	var genericID string
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindFunction {
			owners[node.StartLine+1] = node.ID
		}
		if node.Kind == basetypes.KindGenericParam && node.Name == "T" && node.StartLine == 87 {
			genericID = node.ID
			if node.Meta[basetypes.MetaBound] != "GenericBase" {
				t.Errorf("generic bound=%v", node.Meta[basetypes.MetaBound])
			}
		}
	}
	if genericID == "" {
		t.Fatal("missing bounded generic")
	}
	wantConfig := map[int]string{101: "TOKEN", 105: "TOKEN"}
	wantPubSub := map[int]string{109: "redis", 113: "redis", 117: "kafka"}
	seen := map[int]int{}
	asyncCalls := map[string]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.py" {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeSpawns:
			if edge.Line == 96 {
				t.Errorf("unproven library scheduling persisted as spawn: %+v", edge)
			}
		case basetypes.EdgeCalls:
			if edge.Line == 96 {
				if edge.From != owners[96] {
					t.Errorf("async call owner=%+v", edge)
				}
				asyncCalls[basetypes.ToNodeFromID(edge.To).Name]++
			}
		case basetypes.EdgeReadsConfig:
			if want, ok := wantConfig[edge.Line]; ok {
				if edge.From != owners[edge.Line] || basetypes.ToNodeFromID(edge.To).Name != want {
					t.Errorf("config=%+v", edge)
				}
				seen[edge.Line]++
			}
		case basetypes.EdgeEmits:
			if want, ok := wantPubSub[edge.Line]; ok {
				if edge.From != owners[edge.Line] || edge.Meta[basetypes.MetaTransport] != want {
					t.Errorf("pubsub=%+v", edge)
				}
				seen[edge.Line]++
			}
		}
	}
	for _, line := range []int{101, 105, 109, 113, 117} {
		if seen[line] != 1 {
			t.Errorf("line %d facts=%d, want 1", line, seen[line])
		}
	}
	if len(asyncCalls) != 2 || asyncCalls["worker"] != 1 || asyncCalls["create_task"] != 1 {
		t.Errorf("original async calls=%v, want worker and create_task once", asyncCalls)
	}
	diagnostics := 0
	for _, sample := range indexed.Quality.DiagnosticSamples {
		if sample.FilePath == "Flow.py" && sample.Detail.Code == basetypes.DiagnosticAsyncExecutionUnproven && sample.Detail.Line == 96 {
			diagnostics++
			if sample.Detail.NodeID != owners[96] || sample.Detail.Column != 12 {
				t.Errorf("async diagnostic=%+v", sample)
			}
		}
	}
	if diagnostics != 1 {
		t.Errorf("async execution diagnostics=%d, want 1", diagnostics)
	}
}

// TestPythonConfigAndPubSubCorrectionsPersist checks alias and dynamic-topic facts after indexing.
func TestPythonConfigAndPubSubCorrectionsPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/python", DefaultConfig())
	owners := map[int]string{}
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node != nil && node.Kind == basetypes.KindFunction {
			owners[node.StartLine+1] = node.ID
		}
	}
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.SourceFile != "Flow.py" {
			continue
		}
		if edge.Kind == basetypes.EdgeReadsConfig {
			key := basetypes.ToNodeFromID(edge.To).Name
			if key == "GHOST_TOKEN" || key == "SHADOWED_TOKEN" {
				t.Errorf("string literal persisted false config read: %+v", edge)
			}
			if edge.Line == 124 {
				if key != "ALIASED_TOKEN" || edge.From != owners[124] {
					t.Errorf("aliased config=%+v", edge)
				}
				seen[124]++
			}
		}
		if edge.Kind == basetypes.EdgeEmits {
			if edge.Line == 136 {
				t.Errorf("dynamic topic persisted as a concrete event: %+v", edge)
			}
			if edge.Line == 132 {
				if basetypes.ToNodeFromID(edge.To).Name != "jobs.created" || edge.From != owners[132] {
					t.Errorf("named topic=%+v", edge)
				}
				seen[132]++
			}
		}
	}
	if seen[124] != 1 || seen[132] != 1 {
		t.Errorf("persisted facts=%v", seen)
	}
}
