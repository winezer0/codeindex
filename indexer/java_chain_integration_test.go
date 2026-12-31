package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaChainedReceiver preserves field and call targets in Phase 1-3.
func TestIndexJavaChainedReceiver(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "Chain.java", name: "run", kind: basetypes.KindMethod, typeName: "Chain"})
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "Chain.java", name: "x", kind: basetypes.KindField, typeName: "Box"})
	reads, args, calls := 0, 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Line != 5 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && edge.From == owner.ID && edge.To == field.ID {
			reads++
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == field.ID && edge.Meta[basetypes.MetaCallerCallable] == owner.ID {
			args++
		}
		if edge.Kind == basetypes.EdgeCalls && edge.From == owner.ID && edge.Meta[basetypes.MetaReceiverType] == "Box" {
			calls++
		}
	}
	if reads != 1 || args != 1 || calls != 1 {
		t.Errorf("indexed chain facts reads=%d args=%d calls=%d", reads, args, calls)
	}
}

// TestIndexJavaMethodReturnChain preserves the declared return type across a field chain.
func TestIndexJavaMethodReturnChain(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "ReturnChain.java", name: "run", kind: basetypes.KindMethod, typeName: "ReturnChain"})
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "ReturnChain.java", name: "x", kind: basetypes.KindField, typeName: "ReturnBox"})
	reads, args, calls := 0, 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "ReturnChain.java" || edge.Line != 6 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && edge.From == owner.ID && edge.To == field.ID {
			reads++
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == field.ID && edge.Meta[basetypes.MetaCallerCallable] == owner.ID {
			args++
		}
		if edge.Kind == basetypes.EdgeCalls && edge.From == owner.ID && edge.Meta[basetypes.MetaReceiverType] == "ReturnBox" {
			calls++
		}
	}
	if reads != 1 || args != 1 || calls != 1 {
		t.Errorf("method return chain reads=%d args=%d calls=%d", reads, args, calls)
	}
}

// TestIndexJavaTypedMethodReturnChain verifies cross-class receiver evidence.
func TestIndexJavaTypedMethodReturnChain(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "ReturnChain.java", name: "run", kind: basetypes.KindMethod, typeName: "ReturnUse"})
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "ReturnChain.java", name: "x", kind: basetypes.KindField, typeName: "ReturnBox"})
	reads, args, calls := 0, 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "ReturnChain.java" || edge.Line != 11 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && edge.From == owner.ID && edge.To == field.ID {
			reads++
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.From == field.ID && edge.Meta[basetypes.MetaCallerCallable] == owner.ID {
			args++
		}
		if edge.Kind == basetypes.EdgeCalls && edge.From == owner.ID && edge.Meta[basetypes.MetaReceiverType] == "ReturnBox" {
			calls++
		}
	}
	if reads != 1 || args != 1 || calls != 1 {
		t.Errorf("cross-class method chain reads=%d args=%d calls=%d", reads, args, calls)
	}
}

// TestIndexJavaSameArityReturns checks exact argument types in persisted field facts.
func TestIndexJavaSameArityReturns(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "OverloadChain.java", name: "run", kind: basetypes.KindMethod, typeName: "OverloadChain"})
	box := requireTruthNode(t, graph, truthNode{fileSuffix: "OverloadChain.java", name: "x", kind: basetypes.KindField, typeName: "OverloadBox"})
	other := requireTruthNode(t, graph, truthNode{fileSuffix: "OverloadChain.java", name: "x", kind: basetypes.KindField, typeName: "OverloadOtherBox"})
	want := map[int]string{10: box.ID, 11: other.ID}
	seen := map[int]int{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "OverloadChain.java" || edge.Kind != basetypes.EdgeReads || edge.From != owner.ID {
			continue
		}
		if target, ok := want[edge.Line]; ok && (edge.To == box.ID || edge.To == other.ID) {
			seen[edge.Line]++
			if edge.To != target {
				t.Errorf("line %d field=%q, want %q", edge.Line, edge.To, target)
			}
		}
	}
	if seen[10] != 1 || seen[11] != 1 {
		t.Errorf("overloaded field reads=%#v", seen)
	}
}

// TestIndexJavaExternalReturnDoesNotBorrowLocalMethod checks cross-file evidence.
func TestIndexJavaExternalReturnDoesNotBorrowLocalMethod(t *testing.T) {
	for _, mode := range []struct {
		name    string
		options pipeline.ExtractOptions
	}{
		{name: "default", options: pipeline.DefaultExtractOptions()},
		{name: "full", options: pipeline.FullValueFlowOptions()},
		{name: "full_only", options: func() pipeline.ExtractOptions {
			options := pipeline.FullValueFlowOptions()
			options.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
			return options
		}()},
	} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.options
			graph, _, _ := IndexVulnDemoFixture(t, "java-chain", cfg)
			owner := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalUse.java", name: "run", kind: basetypes.KindMethod, typeName: "ExternalUse"})
			decoy := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalUse.java", name: "x", kind: basetypes.KindField, typeName: "DecoyBox"})
			field := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSupplier.java", name: "x", kind: basetypes.KindField, typeName: "ExternalBox"})
			send := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSupplier.java", name: "send", kind: basetypes.KindMethod, typeName: "ExternalBox"})
			factory := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSupplier.java", name: "makeHolder", kind: basetypes.KindMethod, typeName: "ExternalSupplier"})
			calls, factoryCalls, fieldReads, fieldArgs, sendCalls := 0, 0, 0, 0, 0
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if edge == nil || edge.SourceFile != "ExternalUse.java" || edge.Line != 6 {
					continue
				}
				if (edge.Kind == basetypes.EdgeReads && edge.To == decoy.ID) || (edge.Kind == basetypes.EdgeArgOf && edge.From == decoy.ID) {
					t.Errorf("cross-file call borrowed local method: %#v", edge)
				}
				if edge.Kind == basetypes.EdgeCalls && edge.From == owner.ID {
					calls++
					if edge.To == factory.ID {
						factoryCalls++
					}
					if edge.Meta[basetypes.MetaReceiverType] == "DecoyBox" {
						t.Errorf("cross-file call borrowed DecoyBox: %#v", edge)
					}
					if edge.To == send.ID {
						sendCalls++
					}
				}
				if edge.Kind == basetypes.EdgeReads && edge.From == owner.ID && edge.To == field.ID {
					fieldReads++
				}
				if edge.Kind == basetypes.EdgeArgOf && edge.From == field.ID && edge.Meta[basetypes.MetaCallerCallable] == owner.ID {
					fieldArgs++
				}
			}
			if calls != 4 || factoryCalls != 2 {
				t.Errorf("cross-file calls=%d factory calls=%d, want four calls and two factory occurrences", calls, factoryCalls)
			}
			if fieldReads != 1 || fieldArgs != 1 || sendCalls != 1 {
				for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
					if edge.Kind == basetypes.EdgeCalls && edge.From == owner.ID {
						t.Logf("CHAIN_CALL %+v meta=%+v", edge, edge.Meta)
					}
				}
				t.Errorf("cross-file chain reads=%d args=%d send=%d", fieldReads, fieldArgs, sendCalls)
			}
		})
	}
}

// TestIndexJavaMissingReturnDeclarationStaysUnresolved rejects guessed chain members.
func TestIndexJavaMissingReturnDeclarationStaysUnresolved(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, result := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "UnknownUse.java", name: "run", kind: basetypes.KindMethod, typeName: "UnknownUse"})
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "UnknownUse.java" || edge.Line != 6 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && edge.From == owner.ID && basetypes.IsResolvedTarget(edge.To) {
			t.Errorf("unknown return resolved a field: %#v", edge)
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Meta[basetypes.MetaCallerCallable] == owner.ID && basetypes.IsResolvedTarget(edge.From) {
			t.Errorf("unknown return resolved an argument source: %#v", edge)
		}
	}
	foundPending := false
	for _, fact := range result.UnresolvedDataflowEvidence {
		if fact.SourceFile == "UnknownUse.java" && fact.Line == 6 && fact.Kind == basetypes.EdgeArgOf {
			foundPending = true
		}
	}
	if !foundPending {
		t.Fatal("missing unresolved argument evidence for unknown return type")
	}
}

// TestIndexJavaAmbiguousReturnChainStaysUnresolved keeps overloads conservative.
func TestIndexJavaAmbiguousReturnChainStaysUnresolved(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, result := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "AmbiguousUse.java", name: "run", kind: basetypes.KindMethod, typeName: "AmbiguousUse"})
	externalField := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSupplier.java", name: "x", kind: basetypes.KindField, typeName: "ExternalBox"})
	decoyField := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalUse.java", name: "x", kind: basetypes.KindField, typeName: "DecoyBox"})
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.SourceFile != "AmbiguousUse.java" || edge.Line != 7 {
			continue
		}
		if edge.Kind == basetypes.EdgeReads && edge.From == owner.ID && basetypes.IsResolvedTarget(edge.To) {
			t.Errorf("ambiguous overload resolved a field: %#v", edge)
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Meta[basetypes.MetaCallerCallable] == owner.ID && (edge.From == externalField.ID || edge.From == decoyField.ID) {
			t.Errorf("ambiguous overload resolved an argument source: %#v", edge)
		}
	}
	foundPending := false
	for _, fact := range result.UnresolvedDataflowEvidence {
		if fact.SourceFile == "AmbiguousUse.java" && fact.Line == 7 && fact.Kind == basetypes.EdgeArgOf {
			foundPending = true
		}
	}
	if !foundPending {
		t.Fatal("missing unresolved argument evidence for ambiguous return type")
	}
}

// TestIndexJavaExternalReturnFieldWrites keeps assignment and update targets exact.
func TestIndexJavaExternalReturnFieldWrites(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "java-chain", cfg)
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalUse.java", name: "write", kind: basetypes.KindMethod, typeName: "ExternalUse"})
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSupplier.java", name: "x", kind: basetypes.KindField, typeName: "ExternalBox"})
	decoy := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalUse.java", name: "x", kind: basetypes.KindField, typeName: "DecoyBox"})
	writes, reads := 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.From != owner.ID || edge.SourceFile != "ExternalUse.java" || edge.Line != 7 {
			continue
		}
		if edge.Kind == basetypes.EdgeWrites || edge.Kind == basetypes.EdgeReads {
			if edge.To == decoy.ID {
				t.Errorf("write borrowed decoy: %#v", edge)
			}
			if edge.To == field.ID {
				if edge.Kind == basetypes.EdgeWrites {
					writes++
				} else {
					reads++
				}
			}
		}
	}
	if writes != 2 || reads != 1 {
		t.Errorf("external field writes=%d reads=%d, want 2/1", writes, reads)
	}
}

// TestIndexJavaReturnChainRejectsPrivateMethod keeps inaccessible members unresolved.
func TestIndexJavaReturnChainRejectsPrivateMethod(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-chain", DefaultConfig())
	owner := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalUse.java", name: "forbidden", kind: basetypes.KindMethod, typeName: "ExternalUse"})
	hidden := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSupplier.java", name: "hidden", kind: basetypes.KindMethod, typeName: "ExternalBox"})
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge.Kind == basetypes.EdgeCalls && edge.From == owner.ID && edge.To == hidden.ID {
			t.Fatalf("private cross-file method was resolved: %#v", edge)
		}
	}
}
