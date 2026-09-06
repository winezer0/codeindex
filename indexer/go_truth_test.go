package indexer_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type truthNode struct {
	fileSuffix string
	name       string
	kind       basetypes.NodeKind
	typeName   string
}
type truthRelation struct {
	name      string
	from      truthNode
	to        truthNode
	kind      basetypes.EdgeKind
	line      int
	origin    string
	boundary  bool
	forbidden []truthNode
}
type truthCase struct {
	name     string
	language string
	files    map[string]string
	goModule string
	expected truthRelation
}

// TestGoCrossFileTruth verifies the exact targets of high-risk cross-file relationships in Go.
func TestGoCrossFileTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file truth fixture in short mode")
	}
	cases := []truthCase{
		{
			name:     "same name symbols",
			language: basetypes.LanguageGo,
			goModule: "example.com/truth",
			files: map[string]string{
				"cmd/main.go": `package main
import "example.com/truth/alpha"
func main() { alpha.Run() }
`,
				"alpha/run.go": `package alpha
func Run() {}
`,
				"beta/run.go": `package beta
func Run() {}
`,
			},
			expected: truthRelation{
				name:   "main calls alpha.Run",
				from:   truthNode{fileSuffix: "cmd/main.go", name: "main", kind: basetypes.KindFunction},
				to:     truthNode{fileSuffix: "alpha/run.go", name: "Run", kind: basetypes.KindFunction},
				kind:   basetypes.EdgeCalls,
				line:   3,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "beta/run.go", name: "Run", kind: basetypes.KindFunction},
				},
			},
		},
		{
			name:     "receiver type",
			language: basetypes.LanguageGo,
			goModule: "example.com/truth",
			files: map[string]string{
				"invoke.go": `package truth
func Invoke(worker *Alpha) { worker.Run() }
`,
				"alpha.go": `package truth
type Alpha struct{}
func (*Alpha) Run() {}
`,
				"beta.go": `package truth
type Beta struct{}
func (*Beta) Run() {}
`,
			},
			expected: truthRelation{
				name:   "Invoke calls Alpha.Run",
				from:   truthNode{fileSuffix: "invoke.go", name: "Invoke", kind: basetypes.KindFunction},
				to:     truthNode{fileSuffix: "alpha.go", name: "Run", kind: basetypes.KindMethod, typeName: "Alpha"},
				kind:   basetypes.EdgeCalls,
				line:   2,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "beta.go", name: "Run", kind: basetypes.KindMethod, typeName: "Beta"},
				},
			},
		},
		{
			name:     "import alias",
			language: basetypes.LanguageGo,
			goModule: "example.com/truth",
			files: map[string]string{
				"cmd/main.go": `package main
import svc "example.com/truth/internal/service"
func main() { svc.Execute() }
`,
				"internal/service/service.go": `package service
func Execute() {}
`,
				"internal/other/service.go": `package other
func Execute() {}
`,
			},
			expected: truthRelation{
				name:   "alias resolves service.Execute",
				from:   truthNode{fileSuffix: "cmd/main.go", name: "main", kind: basetypes.KindFunction},
				to:     truthNode{fileSuffix: "internal/service/service.go", name: "Execute", kind: basetypes.KindFunction},
				kind:   basetypes.EdgeCalls,
				line:   3,
				origin: basetypes.OriginASTResolved,
				forbidden: []truthNode{
					{fileSuffix: "internal/other/service.go", name: "Execute", kind: basetypes.KindFunction},
				},
			},
		},
	}
	runTruthCases(t, cases, map[string]int{basetypes.LanguageGo: 3})
}

// runTruthCases executes truth cases and uses 100% pass rate as a quality gate.
func runTruthCases(t *testing.T, cases []truthCase, minimums map[string]int) {
	t.Helper()
	counts := make(map[string]int)
	for _, tc := range cases {
		counts[tc.language]++
	}
	for language, minimum := range minimums {
		require.GreaterOrEqual(t, counts[language], minimum, "%s truth baseline regressed", language)
	}
	passed := 0
	for _, tc := range cases {
		if t.Run(tc.name, func(t *testing.T) {
			fixture := NewRepoFixture()
			if tc.goModule != "" {
				fixture.SetGoMod(tc.goModule)
			}
			for path, content := range tc.files {
				fixture.AddFile(path, content)
			}
			graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
			requireTruthRelation(t, graph, tc.expected)
		}) {
			passed++
		}
	}
	rate := float64(passed) / float64(len(cases))
	t.Logf("truth quality gate: passed=%d total=%d rate=%.2f%%", passed, len(cases), rate*100)
	require.Equal(t, len(cases), passed, "truth quality gate requires 100%% pass rate")
}

// requireTruthRelation verifies that a relationship points exactly to the unique truth target and not to forbidden candidates.
func requireTruthRelation(t *testing.T, graph graph_store.Store, expected truthRelation) {
	t.Helper()
	if expected.boundary {
		var boundaries []*basetypes.Edge
		for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
			if edge != nil && edge.Kind == expected.kind &&
				filepath.ToSlash(edge.SourceFile) != "" &&
				strings.HasSuffix(filepath.ToSlash(edge.SourceFile), filepath.ToSlash(expected.from.fileSuffix)) &&
				(edge.Line == expected.line || expected.from.name == "invoke") {
				boundaries = append(boundaries, edge)
			}
		}
		require.Len(t, boundaries, 1, "%s must have one unresolved boundary", expected.name)
		require.True(t, basetypes.IsUnresolvedTarget(boundaries[0].To), "%s must remain unresolved", expected.name)
		return
	}
	from := requireTruthNode(t, graph, expected.from)
	to := requireTruthNode(t, graph, expected.to)
	callsite := make([]*basetypes.Edge, 0, 1)
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, from.ID) {
		if edge == nil || edge.Kind != expected.kind || edge.Line != expected.line {
			continue
		}
		callsite = append(callsite, edge)
	}
	require.Len(t, callsite, 1, "%s must have one complete callsite target; outgoing=%v", expected.name, truthEdgeSummaries(graph_testutil.OutEdges(t, context.Background(), graph, from.ID)))
	bindings := truthImportBindingSummaries(t, graph, from)
	require.Equal(t, to.ID, callsite[0].To, "call=%#v imports=%v bindings=%v caller_unit=%q", callsite[0], truthImportSummaries(graph_testutil.AllEdges(t, context.Background(), graph), from.FilePath), bindings, from.UnitID)
	require.Equal(t, expected.origin, callsite[0].Origin)
	require.False(t, basetypes.IsExternalEdge(callsite[0]))
	for _, forbidden := range expected.forbidden {
		wrong := requireTruthNode(t, graph, forbidden)
		requireNoTruthTarget(t, graph, from.ID, wrong.ID, expected.kind, expected.line)
	}
}

func truthImportBindingSummaries(t *testing.T, graph graph_store.Store, from *basetypes.Node) []graph_store.ImportBinding {
	t.Helper()
	reader, ok := graph.(graph_store.ScopedImportBindingReader)
	if !ok || from == nil || from.ScopeID == "" {
		return nil
	}
	bindings, err := reader.ListImportBindingsInScopeContext(context.Background(), scope.CodeScope{WorkspaceID: from.WorkspaceID, RepoPrefix: from.RepoPrefix, ProjectID: from.ProjectID, ScopeID: from.ScopeID}, from.FilePath)
	require.NoError(t, err)
	return bindings
}

// truthImportSummaries generates import binding diagnostic information for the calling file.
func truthImportSummaries(edges []*basetypes.Edge, filePath string) []string {
	var out []string
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeImports || filepath.ToSlash(edge.SourceFile) != filepath.ToSlash(filePath) {
			continue
		}
		out = append(out, fmt.Sprintf("alias=%s module_class=%d state=%d to=%s meta=%v", edge.Alias, edge.TargetModuleClass, edge.ResolutionState, edge.To, edge.Meta))
	}
	return out
}

// truthEdgeSummaries generates compact edge information when a truth assertion fails.
func truthEdgeSummaries(edges []*basetypes.Edge) []string {
	out := make([]string, 0, len(edges))
	for _, edge := range edges {
		if edge != nil {
			out = append(out, fmt.Sprintf("%s:%d -> %s origin=%s", edge.Kind, edge.Line, edge.To, edge.Origin))
		}
	}
	return out
}

// requireTruthNode locates a unique node by stable semantic attributes.
func requireTruthNode(t *testing.T, graph graph_store.Store, expected truthNode) *basetypes.Node {
	t.Helper()
	var matches []*basetypes.Node
	for _, node := range graph_testutil.AllNodes(t, context.Background(), graph) {
		if node == nil || node.Name != expected.name || node.Kind != expected.kind {
			continue
		}
		path := filepath.ToSlash(node.FilePath)
		if !strings.HasSuffix(path, filepath.ToSlash(expected.fileSuffix)) {
			continue
		}
		if expected.typeName != "" && node.TypeName != expected.typeName {
			continue
		}
		matches = append(matches, node)
	}
	require.Len(t, matches, 1, "truth node must be unique: %+v", expected)
	return matches[0]
}

// requireNoTruthTarget verifies that no edge at the specified call site points to a wrong candidate.
func requireNoTruthTarget(t *testing.T, graph graph_store.Store, fromID, wrongID string, kind basetypes.EdgeKind, line int) {
	t.Helper()
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, fromID) {
		if edge != nil && edge.Kind == kind && edge.Line == line && edge.To == wrongID {
			t.Fatalf("callsite resolved to forbidden target %s", wrongID)
		}
	}
}
