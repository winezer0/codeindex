package indexer_test

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestKotlinReceiverJoinPersistsThroughIndexing checks full-flow and resolved-call consistency.
func TestKotlinReceiverJoinPersistsThroughIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "receiver-flow/kotlin", cfg)
	conflict := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.kt", name: "conflict", kind: basetypes.KindFunction})
	same := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.kt", name: "same", kind: basetypes.KindFunction})
	wrapped := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.kt", name: "wrapped", kind: basetypes.KindFunction})
	a := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.kt", name: "sink", kind: basetypes.KindMethod, typeName: "A"})
	b := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.kt", name: "sink", kind: basetypes.KindMethod, typeName: "B"})
	seenConflict, seenSame, seenArg, seenWrappedCall, seenWrappedArg := false, false, false, false, false
	edges := graph_testutil.AllEdges(t, context.Background(), graph)
	aParams := map[string]bool{}
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeParamOf && edge.To == a.ID {
			aParams[edge.From] = true
		}
	}
	for _, edge := range edges {
		if edge == nil || edge.SourceFile == "" {
			continue
		}
		if edge.From == conflict.ID && edge.Kind == basetypes.EdgeCalls && edge.Line == 11 {
			seenConflict = true
			if edge.To == b.ID || edge.Meta[basetypes.MetaReceiverType] != nil {
				t.Errorf("conflicting receiver was confirmed: %#v", edge)
			}
		}
		if edge.From == same.ID && edge.Kind == basetypes.EdgeCalls && edge.Line == 17 {
			seenSame = true
			if edge.To != b.ID {
				t.Errorf("same-type receiver call=%#v, want B.sink", edge)
			}
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 11 {
			seenArg = true
			if edge.To == b.ID || basetypes.ToNodeFromID(edge.To).TypeName == "B" {
				t.Errorf("conflicting receiver arg_of=%#v, must stay unresolved", edge)
			}
		}
		if edge.From == wrapped.ID && edge.Kind == basetypes.EdgeCalls && edge.Line == 22 {
			seenWrappedCall = true
			if edge.To != a.ID || edge.Meta[basetypes.MetaReceiverType] != "A" {
				t.Errorf("wrapped call=%#v, want A.sink", edge)
			}
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 22 {
			seenWrappedArg = true
			if edge.To != a.ID && !aParams[edge.To] {
				t.Errorf("wrapped arg=%#v, want A receiver", edge)
			}
		}
	}
	if !seenConflict || !seenSame || !seenArg || !seenWrappedCall || !seenWrappedArg {
		t.Errorf("indexed facts conflict/same/arg/wrapped_call/wrapped_arg=%v/%v/%v/%v/%v, want all", seenConflict, seenSame, seenArg, seenWrappedCall, seenWrappedArg)
	}
	engine, err := querycompose.NewEngine(t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, from, to string
		want           bool
	}{
		{"conflict_stays_unknown", conflict.ID, b.ID, false},
		{"same_reaches_b", same.ID, b.ID, true},
		{"wrapped_reaches_a", wrapped.ID, a.ID, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Traverse.QueryContext(t.Context(), graphquery.QueryRequest{
				Starts: []string{tc.from}, Targets: []string{tc.to}, Direction: querypolicy.DirectionForward,
				Policy: querypolicy.Policy{Projection: querypolicy.ProjectionPersistedOnly, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, Budget: querypolicy.Budget{MaxDepth: 4, MaxPaths: 10, MaxStates: 1000}, ReturnMode: querypolicy.ReturnShortestPair},
			})
			if err != nil {
				t.Fatal(err)
			}
			if (len(result.Paths) > 0) != tc.want || result.Truncated {
				t.Errorf("paths=%#v truncated=%v, want path=%v", result.Paths, result.Truncated, tc.want)
			}
		})
	}
}

// TestPHPClosureCapturePersistsThroughIndexing checks captured receiver evidence after Phase 3.
func TestPHPClosureCapturePersistsThroughIndexing(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, result := IndexVulnDemoFixture(t, "receiver-flow/php", cfg)
	outer := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "outer", kind: basetypes.KindFunction})
	branch := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "branch", kind: basetypes.KindFunction})
	switches := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "switches", kind: basetypes.KindFunction})
	matching := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "matching", kind: basetypes.KindFunction})
	matchCondition := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "matchCondition", kind: basetypes.KindFunction})
	var closureID string
	nodes := map[string]*basetypes.Node{}
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		nodes[node.ID] = node
		if node.Kind == basetypes.KindClosure && node.StartLine == 7 {
			closureID = node.ID
		}
	}
	if closureID == "" {
		t.Fatal("missing captured closure")
	}
	want := map[int]struct{ owner, receiver string }{
		8: {closureID, "a"}, 11: {closureID, "b"}, 13: {outer.ID, "a"},
	}
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil {
			continue
		}
		if edge.Kind == basetypes.EdgeWrites {
			if expected, ok := want[edge.Line]; ok {
				seen[edge.Line]++
				if edge.From != expected.owner || edge.Meta[basetypes.MetaReceiverType] != expected.receiver {
					t.Errorf("line %d persisted write=%#v, want %#v", edge.Line, edge, expected)
				}
			}
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 9 && edge.From == closureID && edge.Meta[basetypes.MetaReceiverType] != "a" {
			t.Errorf("captured call=%#v, want A receiver", edge)
		}
	}
	for line := range want {
		if seen[line] != 1 {
			t.Errorf("line %d writes=%d, want 1", line, seen[line])
		}
	}
	arrowReads := map[int]struct {
		receiver string
		col      int
	}{18: {"a", 22}, 21: {"b", 31}}
	readCount := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReads {
			continue
		}
		expected, ok := arrowReads[edge.Line]
		if !ok || basetypes.ToNodeFromID(edge.To).Name != "x" {
			continue
		}
		readCount[edge.Line]++
		owner := nodes[edge.From]
		if owner == nil || owner.Kind != basetypes.KindClosure || edge.SourceCol != expected.col || edge.Meta[basetypes.MetaReceiverType] != expected.receiver || basetypes.ToNodeFromID(edge.To).TypeName != expected.receiver {
			t.Errorf("arrow read=%#v, want %#v from closure", edge, expected)
		}
	}
	for line := range arrowReads {
		if readCount[line] != 1 {
			t.Errorf("line %d arrow reads=%d, want 1", line, readCount[line])
		}
	}
	branchCalls := map[int]string{26: "b", 27: "a", 28: "", 34: "b", 35: "a", 36: "a", 38: "", 45: "a", 47: "", 54: "", 56: ""}
	aSink := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "sink", kind: basetypes.KindMethod, typeName: "a"})
	bSink := requireTruthNode(t, graph, truthNode{fileSuffix: "Flow.php", name: "sink", kind: basetypes.KindMethod, typeName: "b"})
	paramOwner := map[string]string{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeParamOf {
			continue
		}
		if edge.To == aSink.ID {
			paramOwner[edge.From] = "a"
		} else if edge.To == bSink.ID {
			paramOwner[edge.From] = "b"
		}
	}
	callCount := map[int]int{}
	callCols := map[int]int{}
	callTargets := map[int]string{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		want, ok := branchCalls[edge.Line]
		if !ok {
			continue
		}
		expectedOwner := branch.ID
		switch {
		case edge.Line >= 50:
			expectedOwner = matchCondition.ID
		case edge.Line >= 41:
			expectedOwner = matching.ID
		case edge.Line >= 34:
			expectedOwner = switches.ID
		}
		if edge.From != expectedOwner {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Method != "sink" && target.Name != "sink" {
			continue
		}
		callCount[edge.Line]++
		callCols[edge.Line] = edge.SourceCol
		callTargets[edge.Line] = edge.To
		if want == "" {
			if target.TypeName != "*" || edge.Meta[basetypes.MetaReceiverType] != nil {
				t.Errorf("post-branch call=%#v, want unresolved", edge)
			}
		} else if target.TypeName != want || edge.Meta[basetypes.MetaReceiverType] != want {
			t.Errorf("branch call=%#v, want receiver %s", edge, want)
		}
	}
	for line := range branchCalls {
		if callCount[line] != 1 {
			t.Errorf("line %d branch calls=%d, want 1", line, callCount[line])
		}
	}
	argCount := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf {
			continue
		}
		want, ok := branchCalls[edge.Line]
		if !ok {
			continue
		}
		argCount[edge.Line]++
		if edge.SourceCol != callCols[edge.Line] || edge.Meta[basetypes.MetaArgIndex] != 1 {
			t.Errorf("line %d argument site=%#v, want call column %d slot 1", edge.Line, edge, callCols[edge.Line])
		}
		target := basetypes.ToNodeFromID(edge.To)
		if want == "" {
			if target.NodeKind != basetypes.KindMethod || target.Method != "sink" || target.TypeName != "*" || target.IsResolved || paramOwner[edge.To] != "" {
				t.Errorf("post-join arg_of=%#v, want unresolved method", edge)
			}
		} else if paramOwner[edge.To] != want || !target.IsResolved {
			t.Errorf("line %d arg_of=%#v, want %s.sink parameter", edge.Line, edge, want)
		}
	}
	for line := range branchCalls {
		if argCount[line] != 1 {
			t.Errorf("line %d arg_of=%d, want 1", line, argCount[line])
		}
	}
	returnCount := 0
	obligationCount := 0
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeReturnsTo || edge.Line != 47 {
			continue
		}
		if edge.Meta[basetypes.MetaValueAssumption] == basetypes.ValueAssumptionOpaqueCall {
			obligationCount++
			fact := basetypes.DataflowFactFromEdge(edge)
			if edge.From != fact.CallerCallable || edge.Meta[basetypes.MetaValueProof] != basetypes.ValueProofCandidate || edge.Meta[basetypes.MetaCandidate] != true || !fact.ReturnsToCall || !fact.HasReturnIndex || fact.ReturnIndex != 0 || edge.SourceCol != callCols[47] || basetypes.ToNodeFromID(edge.To).Name != "q" {
				t.Errorf("invalid match result obligation: %#v", edge)
			}
			continue
		}
		returnCount++
		if edge.From != callTargets[47] || edge.SourceCol != callCols[47] {
			t.Errorf("match return=%#v, want call target %q at column %d", edge, callTargets[47], callCols[47])
		}
	}
	if returnCount != 0 {
		t.Errorf("unresolved match returns_to persisted=%d, want 0", returnCount)
	}
	if obligationCount != 1 {
		t.Errorf("candidate match result obligations=%d, want 1", obligationCount)
	}
	pendingReturns := 0
	for _, fact := range result.UnresolvedDataflowEvidence {
		if fact.Kind != basetypes.EdgeReturnsTo || fact.Line != 47 || fact.SourceFile != "Flow.php" {
			continue
		}
		pendingReturns++
		source := basetypes.ToNodeFromID(fact.SourceKey)
		target := basetypes.ToNodeFromID(fact.TargetID)
		if fact.Reason != "source_unresolved_after_resolution" || source.Method != "sink" || source.TypeName != "*" || target.Name != "q" || target.NodeKind != basetypes.KindLocal {
			t.Errorf("match pending return=%#v, want unresolved sink to local q", fact)
		}
	}
	if pendingReturns != 1 {
		t.Errorf("match pending returns_to=%d, want 1", pendingReturns)
	}
}

// TestReceiverFlowBackendAndSemanticParity keeps AST facts through semantic Phase 3.
func TestReceiverFlowBackendAndSemanticParity(t *testing.T) {
	for _, language := range []string{"kotlin", "php"} {
		t.Run(language, func(t *testing.T) {
			facts := map[string][]string{}
			pending := map[string][]string{}
			for _, backend := range []string{"memory", "sqlite"} {
				t.Run(backend, func(t *testing.T) {
					var store graph_store.Store = graph_memory.New()
					if backend == "sqlite" {
						disk, err := graph_sqlite.Open(":memory:")
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() {
							if err := disk.Close(); err != nil {
								t.Error(err)
							}
						})
						store = disk
					}
					cfg := indexer.DefaultConfig()
					cfg.ParserOptions = pipeline.FullValueFlowOptions()
					cfg.EnableLSP, cfg.EnableSCIP, cfg.EnableTSTypes = false, false, false
					cfg.CrashIsolation = false
					registry := tsmgr.NewRegistry()
					registry.RegisterAll()
					idx, err := indexer.New(store, registry, cfg, nil)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						if err := idx.Close(); err != nil {
							t.Error(err)
						}
					})
					indexResult, err := idx.IndexCtx(t.Context(), otherFixturePath("receiver-flow/"+language))
					if err != nil {
						t.Fatal(err)
					}
					if language == "php" {
						for _, fact := range indexResult.UnresolvedDataflowEvidence {
							if fact.Kind == basetypes.EdgeReturnsTo && fact.SourceFile == "Flow.php" && fact.Line == 47 {
								pending[backend] = append(pending[backend], fmt.Sprintf("%s:%d:%s:%s:%s", fact.SourceFile, fact.Line, fact.SourceKey, fact.TargetID, fact.Reason))
							}
						}
						if len(pending[backend]) != 1 {
							t.Errorf("pending match returns=%v, want one", pending[backend])
						}
					}
					if idx.SemanticMgr() == nil {
						t.Fatal("semantic phase was not enabled")
					}
					facts[backend] = receiverFlowSignatures(graph_testutil.AllEdges(t, context.Background(), store), language)
					if len(facts[backend]) == 0 {
						t.Fatal("missing receiver facts")
					}
				})
			}
			if !slices.Equal(facts["memory"], facts["sqlite"]) {
				t.Errorf("memory=%v sqlite=%v", facts["memory"], facts["sqlite"])
			}
			if language == "php" && !slices.Equal(pending["memory"], pending["sqlite"]) {
				t.Errorf("pending memory=%v sqlite=%v", pending["memory"], pending["sqlite"])
			}
		})
	}
}

// receiverFlowSignatures selects the exact receiver facts protected by parity.
func receiverFlowSignatures(edges []*basetypes.Edge, language string) []string {
	var signatures []string
	for _, edge := range edges {
		if edge == nil || edge.SourceFile == "" {
			continue
		}
		conditionSite := language == "php" && slices.Contains([]int{62, 65, 72, 73, 75, 81, 84}, edge.Line)
		branchArgument := language == "php" && edge.Kind == basetypes.EdgeArgOf && (edge.Line >= 26 && edge.Line <= 28 || edge.Line >= 34 && edge.Line <= 38 || edge.Line == 45 || edge.Line == 47 || edge.Line == 54 || edge.Line == 56 || conditionSite)
		unresolvedCall := language == "php" && edge.Kind == basetypes.EdgeCalls && (edge.Line == 28 || edge.Line == 38 || edge.Line == 47 || edge.Line == 54 || edge.Line == 56 || conditionSite)
		if edge.Meta[basetypes.MetaReceiverType] == nil && !branchArgument && !unresolvedCall {
			continue
		}
		if language == "kotlin" && edge.SourceFile != "Flow.kt" || language == "php" && edge.SourceFile != "Flow.php" {
			continue
		}
		if edge.Kind != basetypes.EdgeCalls && edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites && !branchArgument {
			continue
		}
		signatures = append(signatures, fmt.Sprintf("%s:%d:%d:%s:%s:%s:%v", edge.SourceFile, edge.Line, edge.SourceCol, edge.Kind, edge.From, edge.To, edge.Meta[basetypes.MetaReceiverType]))
	}
	sort.Strings(signatures)
	return signatures
}
