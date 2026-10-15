package indexer_test

import (
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

func TestJavaScriptTypeScriptLoopScopeFlowPersists(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ParserOptions = pipeline.FullValueFlowOptions()
	graph, _, _ := IndexVulnDemoFixture(t, "nested-loop-flow", cfg)

	want := map[string]map[int]string{
		"NestedLoop.js": {7: "inner", 11: "outer", 12: "row"},
		"NestedLoop.ts": {7: "inner", 11: "outer", 12: "row"},
	}
	locals := map[string]map[string]string{}
	for _, node := range testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindParam {
			continue
		}
		for file := range want {
			if !strings.HasSuffix(node.FilePath, file) {
				continue
			}
			if locals[file] == nil {
				locals[file] = map[string]string{}
			}
			if node.Name == "row" && node.Kind == basetypes.KindParam {
				locals[file]["row"] = node.ID
			}
			if node.Name == "value" && node.Kind == basetypes.KindLocal {
				switch node.StartLine {
				case 2:
					locals[file]["outer"] = node.ID
				case 6:
					locals[file]["inner"] = node.ID
				}
			}
		}
	}

	seen := map[string]map[int]int{}
	for _, edge := range testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeArgOf || basetypes.ToNodeFromID(edge.To).Name != "sink" {
			continue
		}
		for file, lines := range want {
			if !strings.HasSuffix(edge.SourceFile, file) {
				continue
			}
			name, expected := lines[edge.Line]
			if !expected {
				continue
			}
			if edge.From != locals[file][name] {
				t.Errorf("%s line %d arg_of source=%q, want %s=%q", file, edge.Line, edge.From, name, locals[file][name])
			}
			if seen[file] == nil {
				seen[file] = map[int]int{}
			}
			seen[file][edge.Line]++
		}
	}
	for file, lines := range want {
		for line, name := range lines {
			if locals[file][name] == "" {
				t.Errorf("%s missing %s binding", file, name)
			}
			if seen[file][line] != 1 {
				t.Errorf("%s line %d sink arg_of count=%d, want 1", file, line, seen[file][line])
			}
		}
	}
}
