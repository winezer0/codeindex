package queryserv

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/csharp"
	"github.com/winezer0/parser/languages/php"
	"github.com/winezer0/parser/languages/python"
	"github.com/winezer0/parser/pipeline"
)

// TestParsedCallableExtentsProveCallsiteOwnership checks source parsing through exact graph ownership.
func TestParsedCallableExtentsProveCallsiteOwnership(t *testing.T) {
	for _, test := range []struct {
		name, file, source, call string
		line                     int
		kind                     basetypes.NodeKind
		make                     func() *pipeline.ExtractPipeline
	}{
		{"php-method", "positions.php", "<?php class T { public function run($value){ return strlen($value); } }", "strlen(", 1, basetypes.KindMethod, php.NewPHPExtractor},
		{"python-lambda", "positions.py", "def run():\n    f = lambda value: print(value)\n    return f\n", "print(", 2, basetypes.KindClosure, python.NewPythonExtractor},
		{"csharp-minimal", "positions.cs", "app.MapGet(\"/x\", () => System.Console.WriteLine(\"ok\"));", "System.Console", 1, basetypes.KindClosure, csharp.NewCSharpExtractor},
	} {
		t.Run(test.name, func(t *testing.T) {
			extractor := test.make()
			t.Cleanup(func() { require.NoError(t, extractor.Close()) })
			contextNode := chainDefinition("context", 1, 1)
			pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{WorkspaceID: contextNode.WorkspaceID, RepoPrefix: contextNode.RepoPrefix, ProjectID: contextNode.ProjectID, ScopeID: contextNode.ScopeID}}
			result, err := extractor.Extract(test.file, []byte(test.source), pc)
			require.NoError(t, err)
			reader := chainFactReader{nodes: make(map[string]*basetypes.Node), files: map[string][]*basetypes.Node{test.file: result.Nodes}}
			for _, node := range result.Nodes {
				reader.nodes[node.ID] = node
			}
			line := strings.Split(test.source, "\n")[test.line-1]
			column := strings.Index(line, test.call) + 1
			require.Positive(t, column)
			site := &basetypes.Node{FilePath: test.file, ScopeID: contextNode.ScopeID, StartLine: test.line, EndLine: test.line, StartCol: column, EndCol: column}
			owner, err := reader.ownerAt(t.Context(), site)
			require.NoError(t, err)
			require.NotNil(t, owner)
			require.Equal(t, test.kind, owner.Kind)
			projected, err := reader.projectNode(t.Context(), owner.ID)
			require.NoError(t, err)
			require.Equal(t, chainFunction(owner), projected.Owner)
			flow, valid := chainfuncsflow.Project(chainfuncsflow.Chain{Nodes: []chainfuncsflow.Node{projected}})
			require.True(t, valid)
			require.Equal(t, []chainfuncsflow.Function{chainFunction(owner)}, flow.Functions)
			incomplete := *owner
			incomplete.EndCol = 0
			require.False(t, chainContains(&incomplete, site), "missing end columns prevent exact callsite ownership")
		})
	}
}
