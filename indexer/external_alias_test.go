package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestExternalImportAliasDoesNotBindLocalSymbol verifies that the real indexing flow preserves the structured source of external aliases.
func TestExternalImportAliasDoesNotBindLocalSymbol(t *testing.T) {
	tests := []struct {
		name      string
		mainFile  string
		mainCode  string
		localFile string
		localCode string
	}{
		{
			name:     "typescript",
			mainFile: "main.ts",
			mainCode: `import { execute as runService } from "external-sdk";
export function main() { runService(); }`,
			localFile: "local.ts",
			localCode: "export function execute() {}",
		},
		{
			name:     "javascript",
			mainFile: "main.js",
			mainCode: `import { execute as runService } from "external-sdk";
export function main() { runService(); }`,
			localFile: "local.js",
			localCode: "export function execute() {}",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := NewRepoFixture().
				AddFile(tc.mainFile, tc.mainCode).
				AddFile(tc.localFile, tc.localCode)
			graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
			var bindingSeen bool
			for edge := range graph_testutil.EdgesByKind(t, context.Background(), graph, basetypes.EdgeImports) {
				if bindings, ok := edge.Meta[basetypes.MetaImportBindings].(map[string]string); ok && bindings["runService"] == "execute" {
					bindingSeen = true
				}
			}
			require.True(t, bindingSeen, "structured import bindings must survive enrichment")
			mainNode := requireTruthNode(t, graph, truthNode{
				fileSuffix: tc.mainFile, name: "main", kind: basetypes.KindFunction,
			})
			var calls []*basetypes.Edge
			for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, mainNode.ID) {
				if edge.Kind == basetypes.EdgeCalls && edge.Line == 2 {
					calls = append(calls, edge)
				}
			}
			require.Len(t, calls, 1)
			target := graph_testutil.Node(t, context.Background(), graph, calls[0].To)
			require.NotNil(t, target)
			require.Equal(t, "execute", target.Name)
			require.Equal(t, "external-sdk", target.PkgName, "edge=%+v target=%+v", calls[0], target)
			require.True(t, basetypes.IsExternalSource(calls[0].Source))
			require.True(t, basetypes.IsExternalSource(target.Source))
		})
	}
}
