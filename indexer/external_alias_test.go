package indexer_test

import (
	"context"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"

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
			reader := graph
			var mainFile *basetypes.Node
			for node := range graph_testutil.NodesByKind(t, context.Background(), graph, basetypes.KindFile) {
				if node.FilePath == tc.mainFile || strings.HasSuffix(node.FilePath, "/"+tc.mainFile) || strings.HasSuffix(node.FilePath, "\\"+tc.mainFile) {
					mainFile = node
					break
				}
			}
			require.NotNil(t, mainFile)
			bindings, err := reader.ListImportBindingsInScopeContext(context.Background(), scope.CodeScope{WorkspaceID: mainFile.WorkspaceID, RepoPrefix: mainFile.RepoPrefix, ProjectID: mainFile.ProjectID, ScopeID: mainFile.ScopeID}, mainFile.FilePath)
			require.NoError(t, err)
			var bindingSeen bool
			for _, binding := range bindings {
				if binding.ImportPath == "external-sdk" && binding.LocalName == "runService" && binding.ImportedName == "execute" {
					bindingSeen = true
				}
			}
			require.True(t, bindingSeen, "structured import binding must be persisted: %+v", bindings)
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
			require.True(t, basetypes.IsExternalEdge(calls[0]), "edge=%+v", calls[0])
			require.True(t, basetypes.IsExternalNode(target), "target=%+v", target)
		})
	}
}
