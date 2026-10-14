package indexer_test

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestIndexJavaTrailingReturnTypes preserves Java return dimensions in stored method facts.
func TestIndexJavaTrailingReturnTypes(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "java-trailing-return", DefaultConfig())
	for _, item := range []struct{ name, raw string }{
		{name: "names", raw: "String[]"},
		{name: "flags", raw: "int[][]"},
		{name: "values", raw: "long[]"},
	} {
		node := requireTruthNode(t, graph, truthNode{fileSuffix: "Use.java", name: item.name, kind: basetypes.KindMethod})
		if node.Meta[basetypes.MetaReturnType] != item.raw {
			t.Errorf("%s return type = %v, want %s", item.name, node.Meta[basetypes.MetaReturnType], item.raw)
		}
	}
}
