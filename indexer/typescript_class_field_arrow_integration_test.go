package indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestTypeScriptClassFieldArrowCallsPersist checks class field closure ownership and calls.
func TestTypeScriptClassFieldArrowCallsPersist(t *testing.T) {
	for _, mode := range []struct {
		name string
		opts pipeline.ExtractOptions
	}{{"default", pipeline.DefaultExtractOptions()}, {"full", pipeline.FullValueFlowOptions()}} {
		t.Run(mode.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = mode.opts
			graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", cfg)
			closureLines := map[int]string{}
			var classID string
			for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
				if node == nil || !strings.HasSuffix(node.FilePath, "ClassFieldArrow.ts") {
					continue
				}
				if node.Kind == basetypes.KindClosure {
					closureLines[node.StartLine] = node.ID
				}
				if node.Kind == basetypes.KindType && node.Name == "FieldArrowHolder" {
					classID = node.ID
				}
			}
			if classID == "" || closureLines[7] == "" || closureLines[8] == "" {
				t.Fatalf("missing class or closures: class=%q closures=%v", classID, closureLines)
			}
			owned := map[int]bool{}
			called := map[int]bool{}
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
				if edge == nil || !strings.HasSuffix(edge.SourceFile, "ClassFieldArrow.ts") {
					continue
				}
				if edge.Kind == basetypes.EdgeMemberOf && edge.To == classID && edge.From == closureLines[edge.Line] {
					owned[edge.Line] = true
				}
				if edge.Kind == basetypes.EdgeCalls && edge.From == closureLines[edge.Line] && edge.Meta[basetypes.MetaReceiver] == "this.service" {
					want := map[int]string{7: "FieldInstanceService", 8: "FieldStaticService"}[edge.Line]
					if edge.Meta[basetypes.MetaReceiverType] != want {
						t.Fatalf("line %d receiver type=%v, want %q", edge.Line, edge.Meta[basetypes.MetaReceiverType], want)
					}
					called[edge.Line] = true
				}
			}
			if !owned[7] || !owned[8] || !called[7] || !called[8] {
				t.Fatalf("owned=%v called=%v", owned, called)
			}
		})
	}
}

// TestTypeScriptClassFieldArrowRenderPersists checks closure-owned JSX after indexing.
func TestTypeScriptClassFieldArrowRenderPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var closureID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindClosure && filepath.Base(node.FilePath) == "ClassFieldRender.tsx" {
			closureID = node.ID
		}
	}
	if closureID == "" {
		t.Fatal("missing class field render closure")
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeRendersChild && edge.From == closureID && basetypes.ToNodeFromID(edge.To).Name == "ClassFieldHeader" && edge.Line == 3 {
			return
		}
	}
	t.Fatal("missing persisted closure-owned ClassFieldHeader render")
}

// TestTypeScriptNestedClassFieldRenderPersists checks nested anonymous closure ownership.
func TestTypeScriptNestedClassFieldRenderPersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	var innerID string
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node != nil && node.Kind == basetypes.KindClosure && node.StartLine == 4 && filepath.Base(node.FilePath) == "NestedClassFieldRender.tsx" {
			innerID = node.ID
		}
	}
	if innerID == "" {
		t.Fatal("missing nested field closure")
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeRendersChild && basetypes.ToNodeFromID(edge.To).Name == "NestedFieldHeader" && edge.Line == 4 {
			if edge.From != innerID {
				t.Fatalf("nested render owner=%q, want %q", edge.From, innerID)
			}
			return
		}
	}
	t.Fatal("missing nested class field render")
}
