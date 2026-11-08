package valueflow_test

import (
	"context"
	"github.com/winezer0/parser/basetypes"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexprep"
)

type fullValueFlowBenchmarkCase struct {
	name      string
	fixture   string
	fileName  string
	candidate string
}

var fullValueFlowBenchmarkCases = []fullValueFlowBenchmarkCase{
	{name: "go_medium", fixture: "go", fileName: "main.go", candidate: "Driver"},
	{name: "typescript_medium", fixture: "typescript", fileName: "main.ts", candidate: "Driver"},
	{name: "python_medium", fixture: "python", fileName: "main.py", candidate: "driver"},
}

// BenchmarkGenerateFullValueFlow compares repeated base and candidate rebuilds across languages.
func BenchmarkGenerateFullValueFlow(b *testing.B) {
	for _, testCase := range fullValueFlowBenchmarkCases {
		b.Run(testCase.name, func(b *testing.B) {
			root := b.TempDir()
			writeBenchmarkCase(b, root, testCase)
			seedPath := filepath.Join(root, "seed.sqlite")
			if _, err := indexprep.Generate(context.Background(), fixtureIndexRequest(root, seedPath, nil)); err != nil {
				b.Fatal(err)
			}
			provider, err := graph_sqlite.OpenReadOnlyValidated(seedPath)
			if err != nil {
				b.Fatal(err)
			}
			candidate := benchmarkCallable(b, provider, testCase.candidate)
			if err := provider.Close(); err != nil {
				b.Fatal(err)
			}

			b.Run("base", func(b *testing.B) {
				request := fixtureIndexRequest(root, filepath.Join(root, "base.sqlite"), nil)
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := indexprep.Generate(context.Background(), request); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("candidate", func(b *testing.B) {
				candidates := []enrichment.FullValueFlowCandidate{{FilePath: testCase.fileName, FunctionID: candidate.ID, Language: candidate.Language}}
				request := fixtureIndexRequest(root, filepath.Join(root, "candidate.sqlite"), candidates)
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := indexprep.Generate(context.Background(), request); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

// writeBenchmarkCase copies complete shared sources and appends the frozen benchmark padding.
func writeBenchmarkCase(tb testing.TB, root string, testCase fullValueFlowBenchmarkCase) {
	tb.Helper()
	copyPreparationFixture(tb, root, testCase.fixture, testCase.fileName, true)
}

// benchmarkCallable resolves a callable without using test-only assertions.
func benchmarkCallable(tb testing.TB, provider *graph_sqlite.Store, name string) *basetypes.Node {
	tb.Helper()
	nodes, err := provider.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: name, Limit: 50})
	if err != nil {
		tb.Fatal(err)
	}
	for _, node := range nodes {
		if node != nil && node.Name == name {
			return node
		}
	}
	tb.Fatalf("callable %q not found", name)
	return nil
}
