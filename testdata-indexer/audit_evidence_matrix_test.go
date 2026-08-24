package testdata_indexer_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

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
	Symbols            bool
	Calls              bool
	LocalAssignment    bool
	ArgumentBinding    bool
	ReturnBinding      bool
	SinkBinding        bool
	Entrypoint         bool
	VoidReturnBinding  bool
	ReversedAssignment bool
	CrossCallBinding   bool
	WrongReturnTarget  bool
}

// TestSupportedLanguageAuditEvidenceMatrix 固化生产索引器对已支持语言输出的审计证据能力。
func TestSupportedLanguageAuditEvidenceMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping supported-language audit fixture in short mode")
	}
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
		"c":      completeAuditEvidence(true),
		"cpp":    completeAuditEvidence(true),
		"cs":     completeAuditEvidence(true),
		"go":     completeAuditEvidence(true),
		"java":   completeAuditEvidence(true),
		"js":     completeAuditEvidence(false),
		"kotlin": completeAuditEvidence(true),
		"php":    completeAuditEvidence(false),
		"python": completeAuditEvidence(false),
		"rust":   completeAuditEvidence(true),
		"ts":     completeAuditEvidence(false),
	}
}

func completeAuditEvidence(entrypoint bool) auditEvidence {
	return auditEvidence{
		Symbols: true, Calls: true, LocalAssignment: true, ArgumentBinding: true,
		ReturnBinding: true, SinkBinding: true, Entrypoint: entrypoint,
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
	return graph_testutil.AllNodes(t, context.Background(), graph), graph_testutil.AllEdges(t, context.Background(), graph)
}

func collectAuditEvidence(nodes []*basetypes.Node, edges []*basetypes.Edge) auditEvidence {
	result := auditEvidence{}
	names := make(map[string]string, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindFunction || node.Kind == basetypes.KindMethod {
			result.Symbols = true
		}
		names[node.ID] = canonicalAuditName(node.Name)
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
			result.LocalAssignment = result.LocalAssignment || auditEndpoints(edge, names, "source", "copied")
			result.ReturnBinding = result.ReturnBinding || auditEndpoints(edge, names, "identity", "result")
			result.ReversedAssignment = result.ReversedAssignment || auditEndpoints(edge, names, "copied", "source")
			result.WrongReturnTarget = result.WrongReturnTarget || invalidReturnTarget(edge, names)
		case basetypes.EdgeArgOf:
			result.ArgumentBinding = result.ArgumentBinding || auditEndpoints(edge, names, "copied", "identityinput")
			result.SinkBinding = result.SinkBinding || auditEndpoints(edge, names, "result", "sinkinput")
			result.CrossCallBinding = result.CrossCallBinding || auditEndpoints(edge, names, "copied", "sinkinput") || auditEndpoints(edge, names, "result", "identityinput")
		case basetypes.EdgeReturnsTo:
			result.ReturnBinding = result.ReturnBinding || auditEndpoints(edge, names, "identity", "result")
			result.WrongReturnTarget = result.WrongReturnTarget || invalidReturnTarget(edge, names)
			from := names[edge.From]
			result.VoidReturnBinding = result.VoidReturnBinding || from == "sink" || from == "forward"
		case basetypes.EdgeFrameworkEntry:
			result.Entrypoint = true
		}
	}
	return result
}

func invalidReturnTarget(edge *basetypes.Edge, names map[string]string) bool {
	return names[edge.From] == "identity" && names[edge.To] != "result" && names[edge.To] != "identityinput"
}

func auditEndpoints(edge *basetypes.Edge, names map[string]string, from, to string) bool {
	return names[edge.From] == from && names[edge.To] == to
}

func canonicalAuditName(name string) string {
	name = strings.TrimPrefix(name, "$")
	return strings.ReplaceAll(strings.ToLower(name), "_", "")
}

func auditLanguageFixtures() []auditLanguageFixture {
	fixtures := []auditLanguageFixture{
		{language: "c", fileName: "main.c", source: "char *identity(char *identityInput) { return identityInput; }\nvoid sink(char *sinkInput) {}\nvoid forward(char *source) { char *copied = source; char *result = identity(copied); sink(result); }\nint main() { forward(\"x\"); return 0; }\n"},
		{language: "cpp", fileName: "main.cpp", source: "int identity(int identityInput) { return identityInput; }\nvoid sink(int sinkInput) {}\nvoid forward(int source) { int copied = source; int result = identity(copied); sink(result); }\nint main() { forward(1); return 0; }\n"},
		{language: "cs", fileName: "Program.cs", source: "class Program { static string Identity(string identityInput) { return identityInput; } static void Sink(string sinkInput) {} static void Forward(string source) { string copied = source; string result = Identity(copied); Sink(result); } static void Main() { Forward(\"x\"); } }\n"},
		{language: "go", fileName: "main.go", source: "package main\nfunc identity(identityInput string) string { return identityInput }\nfunc sink(sinkInput string) {}\nfunc forward(source string) { copied := source; result := identity(copied); sink(result) }\nfunc main() { forward(\"x\") }\n"},
		{language: "java", fileName: "Main.java", source: "class Main { static String identity(String identityInput) { return identityInput; } static void sink(String sinkInput) {} static void forward(String source) { String copied = source; String result = identity(copied); sink(result); } public static void main(String[] args) { forward(\"x\"); } }\n"},
		{language: "js", fileName: "main.js", source: "function identity(identityInput) { return identityInput; }\nfunction sink(sinkInput) {}\nfunction forward(source) { const copied = source; const result = identity(copied); sink(result); }\nforward('x');\n"},
		{language: "kotlin", fileName: "Main.kt", source: "fun identity(identityInput: String): String { return identityInput }\nfun sink(sinkInput: String) {}\nfun forward(source: String) { val copied = source; val result = identity(copied); sink(result) }\nfun main() { forward(\"x\") }\n"},
		{language: "php", fileName: "main.php", source: "<?php\nfunction identity($identityInput) { return $identityInput; }\nfunction sink($sinkInput) {}\nfunction forward($source) { $copied = $source; $result = identity($copied); sink($result); }\nforward('x');\n"},
		{language: "python", fileName: "main.py", source: "def identity(identityInput):\n    return identityInput\ndef sink(sinkInput):\n    pass\ndef forward(source):\n    copied = source\n    result = identity(copied)\n    sink(result)\nforward('x')\n"},
		{language: "rust", fileName: "main.rs", source: "fn identity(identity_input: &str) -> &str { identity_input }\nfn sink(sink_input: &str) {}\nfn forward(source: &str) { let copied = source; let result = identity(copied); sink(result); }\nfn main() { forward(\"x\"); }\n"},
		{language: "ts", fileName: "main.ts", source: "function identity(identityInput: string): string { return identityInput; }\nfunction sink(sinkInput: string): void {}\nfunction forward(source: string): void { const copied = source; const result = identity(copied); sink(result); }\nforward('x');\n"},
	}
	sort.SliceStable(fixtures, func(i, j int) bool { return fixtures[i].language < fixtures[j].language })
	return fixtures
}
