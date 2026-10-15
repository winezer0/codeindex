package indexer_test

import (
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexJavaCrossFileInheritedField checks a superclass field in another file.
func TestIndexJavaCrossFileInheritedField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-cross-file-field", DefaultConfig())
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "Base.java", name: "x", kind: basetypes.KindField, typeName: "Base"})
	method := requireTruthNode(t, graph, truthNode{fileSuffix: "Sub.java", name: "run", kind: basetypes.KindMethod, typeName: "Sub"})
	externalMethod := requireTruthNode(t, graph, truthNode{fileSuffix: "ExternalSub.java", name: "run", kind: basetypes.KindMethod, typeName: "ExternalSub"})
	privateField := requireTruthNode(t, graph, truthNode{fileSuffix: "PrivateBase.java", name: "secret", kind: basetypes.KindField, typeName: "PrivateBase"})
	privateMethod := requireTruthNode(t, graph, truthNode{fileSuffix: "PrivateSub.java", name: "run", kind: basetypes.KindMethod, typeName: "PrivateSub"})
	want := map[basetypes.EdgeKind]bool{basetypes.EdgeReads: false, basetypes.EdgeWrites: false}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.From == privateMethod.ID && edge.To == privateField.ID && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) {
			t.Fatalf("private superclass field was inherited: %#v", edge)
		}
		if edge != nil && edge.From == externalMethod.ID && edge.To == field.ID && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) {
			t.Fatalf("qualified external parent borrowed a local field: %#v", edge)
		}
		if edge == nil || edge.From != method.ID || edge.Line != 4 || edge.SourceCol != 18 {
			continue
		}
		if _, ok := want[edge.Kind]; ok {
			if edge.From != method.ID || edge.To != field.ID || want[edge.Kind] {
				t.Fatalf("unexpected inherited field edge: %#v", edge)
			}
			want[edge.Kind] = true
		}
	}
	if !want[basetypes.EdgeReads] || !want[basetypes.EdgeWrites] {
		t.Fatalf("missing cross-file field facts: %#v", want)
	}
}

// TestIndexJavaMultilevelInheritedField checks nearest-field precedence across files.
func TestIndexJavaMultilevelInheritedField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-cross-file-field", DefaultConfig())
	privateMethod := requireTruthNode(t, graph, truthNode{fileSuffix: "LeafPrivate.java", name: "run", kind: basetypes.KindMethod, typeName: "LeafPrivate"})
	grandField := requireTruthNode(t, graph, truthNode{fileSuffix: "GrandBase.java", name: "inherited", kind: basetypes.KindField, typeName: "GrandBase"})
	privateField := requireTruthNode(t, graph, truthNode{fileSuffix: "MiddlePrivate.java", name: "inherited", kind: basetypes.KindField, typeName: "MiddlePrivate"})
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.From == privateMethod.ID && (edge.Kind == basetypes.EdgeReads || edge.Kind == basetypes.EdgeWrites) && (edge.To == grandField.ID || edge.To == privateField.ID) {
			t.Fatalf("private intermediate declaration exposed a field: %#v", edge)
		}
	}
	for _, site := range []struct {
		methodType string
		fieldFile  string
		fieldType  string
	}{
		{methodType: "Leaf", fieldFile: "GrandBase.java", fieldType: "GrandBase"},
		{methodType: "LeafShadow", fieldFile: "MiddleShadow.java", fieldType: "MiddleShadow"},
	} {
		t.Run(site.methodType, func(t *testing.T) {
			method := requireTruthNode(t, graph, truthNode{fileSuffix: site.methodType + ".java", name: "run", kind: basetypes.KindMethod, typeName: site.methodType})
			field := requireTruthNode(t, graph, truthNode{fileSuffix: site.fieldFile, name: "inherited", kind: basetypes.KindField, typeName: site.fieldType})
			seen := map[basetypes.EdgeKind]bool{}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if edge == nil || edge.From != method.ID || (edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites) {
					continue
				}
				wantLine := 5
				if edge.Line != wantLine || edge.SourceCol != 18 {
					continue
				}
				if edge.To != field.ID || seen[edge.Kind] {
					t.Fatalf("incorrect nearest inherited field: %#v", edge)
				}
				seen[edge.Kind] = true
			}
			if !seen[basetypes.EdgeReads] || !seen[basetypes.EdgeWrites] {
				t.Fatalf("missing inherited field read/write: %#v", seen)
			}
		})
	}
}

// TestIndexJavaMultilevelInheritedFullOnly checks a cross-file field argument source.
func TestIndexJavaMultilevelInheritedFullOnly(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	cfg.ParserOptions.DisabledStages = map[pipeline.StageID]bool{pipeline.StageBaseValueFlow: true}
	graph, _, _ := IndexVulnDemoFixture(t, "java-cross-file-field", cfg)
	field := requireTruthNode(t, graph, truthNode{fileSuffix: "GrandBase.java", name: "inherited", kind: basetypes.KindField, typeName: "GrandBase"})
	method := requireTruthNode(t, graph, truthNode{fileSuffix: "Leaf.java", name: "run", kind: basetypes.KindMethod, typeName: "Leaf"})
	param := requireTruthNode(t, graph, truthNode{fileSuffix: "Leaf.java", name: "value", kind: basetypes.KindParam})
	shadowField := requireTruthNode(t, graph, truthNode{fileSuffix: "MiddleShadow.java", name: "inherited", kind: basetypes.KindField, typeName: "MiddleShadow"})
	shadowMethod := requireTruthNode(t, graph, truthNode{fileSuffix: "LeafShadow.java", name: "run", kind: basetypes.KindMethod, typeName: "LeafShadow"})
	shadowParam := requireTruthNode(t, graph, truthNode{fileSuffix: "LeafShadow.java", name: "value", kind: basetypes.KindParam})
	privateMethod := requireTruthNode(t, graph, truthNode{fileSuffix: "LeafPrivate.java", name: "run", kind: basetypes.KindMethod, typeName: "LeafPrivate"})
	seen := map[string]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeArgOf && edge.From == field.ID && edge.To == param.ID && edge.Meta[basetypes.MetaCallerCallable] == method.ID && edge.Meta[basetypes.MetaArgIndex] == 1 {
			seen["grand"] = true
		}
		if edge != nil && edge.Kind == basetypes.EdgeArgOf && edge.From == shadowField.ID && edge.To == shadowParam.ID && edge.Meta[basetypes.MetaCallerCallable] == shadowMethod.ID && edge.Meta[basetypes.MetaArgIndex] == 1 {
			seen["shadow"] = true
		}
		if edge != nil && edge.Kind == basetypes.EdgeArgOf && edge.Meta[basetypes.MetaCallerCallable] == privateMethod.ID && (edge.From == field.ID || edge.From == shadowField.ID) {
			t.Fatalf("private intermediate field produced a confirmed argument: %#v", edge)
		}
	}
	if !seen["grand"] || !seen["shadow"] {
		t.Fatalf("missing cross-file inherited field argument: %#v", seen)
	}
}
