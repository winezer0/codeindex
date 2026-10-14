package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaCrossPackageInheritedField checks import identity and Java visibility.
func TestIndexJavaCrossPackageInheritedField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-cross-package-field", DefaultConfig())
	method := requireTruthNode(t, graph, truthNode{fileSuffix: "Sub.java", name: "run", kind: basetypes.KindMethod, typeName: "Sub"})
	fields := map[string]*basetypes.Node{}
	for _, name := range []string{"inherited", "exposed", "packageOnly", "hidden"} {
		fields[name] = requireTruthNode(t, graph, truthNode{fileSuffix: "base/Base.java", name: name, kind: basetypes.KindField, typeName: "Base"})
	}
	seen := map[string]map[basetypes.EdgeKind]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.From != method.ID || (edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites) {
			continue
		}
		for name, field := range fields {
			if edge.To != field.ID {
				continue
			}
			if name == "hidden" || name == "packageOnly" {
				t.Fatalf("inaccessible field resolved: %s %#v", name, edge)
			}
			wantLine := map[string]int{"inherited": 7, "exposed": 8}[name]
			if edge.Line != wantLine {
				continue
			}
			if edge.SourceCol != 9 {
				t.Fatalf("incorrect inherited field location: %#v", edge)
			}
			if seen[name] == nil {
				seen[name] = map[basetypes.EdgeKind]bool{}
			}
			if seen[name][edge.Kind] {
				t.Fatalf("duplicate inherited field edge: %#v", edge)
			}
			seen[name][edge.Kind] = true
		}
	}
	for _, name := range []string{"inherited", "exposed"} {
		if !seen[name][basetypes.EdgeReads] || !seen[name][basetypes.EdgeWrites] {
			t.Errorf("missing cross-package read/write for %s: %#v", name, seen[name])
		}
	}
	qualified := requireTruthNode(t, graph, truthNode{fileSuffix: "QualifiedSub.java", name: "run", kind: basetypes.KindMethod, typeName: "QualifiedSub"})
	qualifiedType := requireTruthNode(t, graph, truthNode{fileSuffix: "QualifiedSub.java", name: "QualifiedSub", kind: basetypes.KindType})
	importedType := requireTruthNode(t, graph, truthNode{fileSuffix: "Sub.java", name: "Sub", kind: basetypes.KindType})
	parentType := requireTruthNode(t, graph, truthNode{fileSuffix: "base/Base.java", name: "Base", kind: basetypes.KindType})
	local := requireTruthNode(t, graph, truthNode{fileSuffix: "client/Base.java", name: "inherited", kind: basetypes.KindField, typeName: "Base"})
	localType := requireTruthNode(t, graph, truthNode{fileSuffix: "client/Base.java", name: "Base", kind: basetypes.KindType})
	parents := map[string]bool{qualifiedType.ID: false, importedType.ID: false}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.From == qualifiedType.ID && edge.Kind == basetypes.EdgeExtends && edge.To == localType.ID {
			t.Fatalf("qualified extends borrowed a local homonym: %#v", edge)
		}
		if edge != nil && edge.Kind == basetypes.EdgeExtends && edge.To == parentType.ID {
			if _, ok := parents[edge.From]; ok {
				parents[edge.From] = true
			}
		}
		if edge != nil && edge.From == qualified.ID && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) && edge.To == local.ID {
			t.Fatalf("qualified parent borrowed a local homonym: %#v", edge)
		}
	}
	for child, found := range parents {
		if !found {
			t.Errorf("missing exact imported/qualified parent for %s", child)
		}
	}
}

// TestIndexJavaCrossPackageInheritedFullOnly checks the field argument source.
func TestIndexJavaCrossPackageInheritedFullOnly(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "java-cross-package-field", cfg)
	method := requireTruthNode(t, graph, truthNode{fileSuffix: "Sub.java", name: "run", kind: basetypes.KindMethod, typeName: "Sub"})
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "base/Base.java", name: "inherited", kind: basetypes.KindField, typeName: "Base"})
	param := requireTruthNode(t, graph, truthNode{fileSuffix: "Sub.java", name: "value", kind: basetypes.KindParam})
	found := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || edge.Meta[basetypes.MetaCallerCallable] != method.ID {
			continue
		}
		if edge.From != field.ID || edge.To != param.ID || edge.Meta[basetypes.MetaArgIndex] != 1 {
			t.Fatalf("incorrect inherited field argument: %#v", edge)
		}
		found = true
	}
	if !found {
		t.Fatal("missing cross-package inherited field argument")
	}
}
