package testdata_indexer_test

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/separser/entrypoints"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

type auditLanguageFixture struct {
	language string
	fileName string
	source   string
}

type auditEvidence struct {
	Symbols    bool
	Calls      bool
	ValueFlow  bool
	ArgOf      bool
	ReturnsTo  bool
	Entrypoint bool
}

// TestSupportedLanguageAuditEvidenceMatrix 固化生产索引器对已支持语言输出的审计证据能力。
func TestSupportedLanguageAuditEvidenceMatrix(t *testing.T) {
	want := expectedAuditEvidence()
	for _, fixture := range auditLanguageFixtures() {
		t.Run(fixture.language, func(t *testing.T) {
			nodes, edges := indexAuditFixture(t, fixture)
			evidence := collectAuditEvidence(nodes, edges)
			require.Equal(t, want[fixture.language], evidence, "audit evidence changed for %s", fixture.language)
		})
	}
}

func expectedAuditEvidence() map[string]auditEvidence {
	return map[string]auditEvidence{
		"c":      {Symbols: true, Calls: true, ArgOf: true, ReturnsTo: true, Entrypoint: true},
		"cpp":    {Symbols: true, Calls: true, ArgOf: true, Entrypoint: true},
		"cs":     {Symbols: true, Calls: true, ArgOf: true, Entrypoint: true},
		"go":     {Symbols: true, Calls: true, ValueFlow: true, ArgOf: true, Entrypoint: true},
		"java":   {Symbols: true, Calls: true, ArgOf: true, Entrypoint: true},
		"js":     {Symbols: true, Calls: true, ValueFlow: true, ArgOf: true},
		"kotlin": {Symbols: true, Calls: true, ArgOf: true, Entrypoint: true},
		"php":    {Symbols: true, Calls: true, ValueFlow: true, ArgOf: true},
		"python": {Symbols: true, Calls: true, ValueFlow: true, ArgOf: true},
		"rust":   {Symbols: true, Calls: true, ArgOf: true, Entrypoint: true},
		"ts":     {Symbols: true, Calls: true, ValueFlow: true, ArgOf: true},
	}
}

func indexAuditFixture(t *testing.T, fixture auditLanguageFixture) ([]*basetypes.Node, []*basetypes.Edge) {
	t.Helper()
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, fixture.fileName), []byte(fixture.source), 0o600))
	graph := graph_memory.New()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	config := indexer.DefaultConfig()
	config.CrashIsolation = false
	config.DisableSemanticEnrichment = true
	config.EnableLSP = false
	config.EnableSCIP = false
	config.MaxWorkers = 1
	config.RepoPrefix = fixture.language
	idx, err := indexer.New(graph, registry, config, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(func() { _ = idx.Close() })
	result, err := idx.IndexCtx(t.Context(), root)
	require.NoError(t, err)
	require.Empty(t, result.FailedFiles)
	return graph.AllNodes(), graph.AllEdges()
}

func collectAuditEvidence(nodes []*basetypes.Node, edges []*basetypes.Edge) auditEvidence {
	result := auditEvidence{}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod {
			result.Symbols = true
		}
		if len(entrypoints.EntryPointKinds(node)) > 0 || node.Name == "main" || node.Name == "Main" {
			result.Entrypoint = true
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		switch edge.Kind {
		case basetypes.EdgeCalls:
			result.Calls = true
		case basetypes.EdgeValueFlow:
			result.ValueFlow = true
		case basetypes.EdgeArgOf:
			result.ArgOf = true
		case basetypes.EdgeReturnsTo:
			result.ReturnsTo = true
		case basetypes.EdgeFrameworkEntry:
			result.Entrypoint = true
		}
	}
	return result
}

func auditLanguageFixtures() []auditLanguageFixture {
	fixtures := []auditLanguageFixture{
		{language: "c", fileName: "main.c", source: "void sink(char *value) {}\nvoid forward(char *input) { sink(input); }\nint main() { forward(\"x\"); return 0; }\n"},
		{language: "cpp", fileName: "main.cpp", source: "void sink(const char *value) {}\nvoid forward(const char *input) { sink(input); }\nint main() { forward(\"x\"); return 0; }\n"},
		{language: "cs", fileName: "Program.cs", source: "class Program { static void Sink(string value) {} static void Forward(string input) { Sink(input); } static void Main() { Forward(\"x\"); } }\n"},
		{language: "go", fileName: "main.go", source: "package main\nfunc sink(value string) {}\nfunc forward(input string) { copied := input; sink(copied) }\nfunc main() { forward(\"x\") }\n"},
		{language: "java", fileName: "Main.java", source: "class Main { static void sink(String value) {} static void forward(String input) { sink(input); } public static void main(String[] args) { forward(\"x\"); } }\n"},
		{language: "js", fileName: "main.js", source: "function sink(value) {}\nfunction forward(input) { const copied = input; sink(copied); }\nforward('x');\n"},
		{language: "kotlin", fileName: "Main.kt", source: "fun sink(value: String) {}\nfun forward(input: String) { sink(input) }\nfun main() { forward(\"x\") }\n"},
		{language: "php", fileName: "main.php", source: "<?php\nfunction sink($value) {}\nfunction forward($input) { $copied = $input; sink($copied); }\nforward('x');\n"},
		{language: "python", fileName: "main.py", source: "def sink(value):\n    pass\ndef forward(input):\n    copied = input\n    sink(copied)\nforward('x')\n"},
		{language: "rust", fileName: "main.rs", source: "fn sink(value: &str) {}\nfn forward(input: &str) { sink(input); }\nfn main() { forward(\"x\"); }\n"},
		{language: "ts", fileName: "main.ts", source: "function sink(value: string): void {}\nfunction forward(input: string): void { const copied = input; sink(copied); }\nforward('x');\n"},
	}
	sort.SliceStable(fixtures, func(i, j int) bool { return fixtures[i].language < fixtures[j].language })
	return fixtures
}
