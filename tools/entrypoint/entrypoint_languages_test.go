package entrypoint

import (
	"context"
	"io"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	indexerlanguage "github.com/winezer0/codeindex/indexer/language"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	clanguage "github.com/winezer0/parser/languages/c_lang"
	"github.com/winezer0/parser/languages/cpp"
	"github.com/winezer0/parser/languages/csharp"
	"github.com/winezer0/parser/languages/golang"
	"github.com/winezer0/parser/languages/java"
	"github.com/winezer0/parser/languages/javascript"
	"github.com/winezer0/parser/languages/kotlin"
	"github.com/winezer0/parser/languages/langutils/callable"
	"github.com/winezer0/parser/languages/php"
	"github.com/winezer0/parser/languages/python"
	"github.com/winezer0/parser/languages/rust"
	"github.com/winezer0/parser/languages/typescript"
)

func TestEntrypointRulesCoverAllLocalLanguages(t *testing.T) {
	main := func(language, name, pkg string, arity int, static bool) *basetypes.Node {
		node := &basetypes.Node{
			Kind: basetypes.KindFunction, Language: language, Name: name, PkgName: pkg,
			ArgCount: basetypes.ArityPtr(basetypes.ExactArity(arity)),
		}
		if static {
			node.Meta = map[string]any{basetypes.MetaIsStatic: true}
		}
		return node
	}

	positive := []struct {
		language string
		name     string
		pkg      string
		arity    int
		static   bool
	}{
		{basetypes.LanguageC, "main", "", 0, false},
		{basetypes.LanguageCpp, "main", "", 2, false},
		{basetypes.LanguageCSharp, "Main", "", 1, true},
		{basetypes.LanguageGo, "main", "main", 0, false},
		{basetypes.LanguageJava, "main", "", 1, true},
		{basetypes.LanguageKotlin, "main", "", 0, false},
		{basetypes.LanguageRust, "main", "", 0, false},
	}
	for _, tc := range positive {
		if !isMainFunction(main(tc.language, tc.name, tc.pkg, tc.arity, tc.static)) {
			t.Errorf("%s main was not recognized", tc.language)
		}
	}

	negative := []struct {
		name string
		node *basetypes.Node
	}{
		{"c wrong arity", main(basetypes.LanguageC, "main", "", 1, false)},
		{"cpp wrong arity", main(basetypes.LanguageCpp, "main", "", 1, false)},
		{"csharp lowercase", main(basetypes.LanguageCSharp, "main", "", 0, true)},
		{"csharp instance", main(basetypes.LanguageCSharp, "Main", "", 0, false)},
		{"go wrong package", main(basetypes.LanguageGo, "main", "other", 0, false)},
		{"go unknown package", main(basetypes.LanguageGo, "main", "", 0, false)},
		{"java instance", main(basetypes.LanguageJava, "main", "", 1, false)},
		{"java wrong arity", main(basetypes.LanguageJava, "main", "", 0, true)},
		{"kotlin wrong arity", main(basetypes.LanguageKotlin, "main", "", 2, false)},
		{"rust wrong arity", main(basetypes.LanguageRust, "main", "", 1, false)},
	}
	for _, tc := range negative {
		if isMainFunction(tc.node) {
			t.Errorf("%s was recognized unexpectedly", tc.name)
		}
	}

	for _, language := range []string{basetypes.LanguageJavaScript, basetypes.LanguageTypeScript, basetypes.LanguagePHP, basetypes.LanguagePython} {
		if isMainFunction(main(language, "main", "", 0, false)) {
			t.Errorf("%s arbitrary main was recognized unexpectedly", language)
		}
	}
}

func TestResolverFindsEntrypointsFromAllLocalExtractors(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		source   string
		extract  func() basetypes.Extractor
		category string
		kind     string
	}{
		{"c", "main.c", "int main(void) { return 0; }", func() basetypes.Extractor { return clanguage.NewCExtractor() }, toolscontract.EntrypointCategoryFunction, "c:main"},
		{"cpp", "main.cpp", "int main(int argc, char **argv) { return argc; }", func() basetypes.Extractor { return cpp.NewCppExtractor() }, toolscontract.EntrypointCategoryFunction, "cpp:main"},
		{"csharp", "Program.cs", "public class Program { public static void Main(string[] args) {} }", func() basetypes.Extractor { return csharp.NewCSharpExtractor() }, toolscontract.EntrypointCategoryFunction, "csharp:main"},
		{"go", "main.go", "package main\nfunc main() {}", func() basetypes.Extractor { return golang.NewGoExtractor() }, toolscontract.EntrypointCategoryFunction, "go:main"},
		{"java", "App.java", "class App { public static void main(String[] args) {} }", func() basetypes.Extractor { return java.NewJavaExtractor() }, toolscontract.EntrypointCategoryFunction, "java:main"},
		{"kotlin", "Main.kt", "fun main() {}", func() basetypes.Extractor { return kotlin.NewKotlinExtractor() }, toolscontract.EntrypointCategoryFunction, "kotlin:main"},
		{"rust", "main.rs", "fn main() {}", func() basetypes.Extractor { return rust.NewRustExtractor() }, toolscontract.EntrypointCategoryFunction, "rust:main"},
		{"javascript", "main.js", "function main() {}", func() basetypes.Extractor { return javascript.NewJavaScriptExtractor() }, toolscontract.EntrypointCategoryModule, "javascript:module"},
		{"typescript", "main.ts", "function main() {}", func() basetypes.Extractor { return typescript.NewTypeScriptExtractor() }, toolscontract.EntrypointCategoryModule, "typescript:module"},
		{"php", "public/index.php", "<?php function main() {}", func() basetypes.Extractor { return php.NewPHPExtractor() }, toolscontract.EntrypointCategoryModule, "php:module"},
		{"python", "cli.py", "if __name__ == \"__main__\":\n    print(\"ok\")\n", func() basetypes.Extractor { return python.NewPythonExtractor() }, toolscontract.EntrypointCategoryModule, "python:module"},
	}

	store := graph_memory.New()
	for _, tc := range tests {
		extractor := tc.extract()
		if closer, ok := extractor.(io.Closer); ok {
			t.Cleanup(func() { _ = closer.Close() })
		}
		result, err := extractor.Extract(tc.file, []byte(tc.source), nil)
		if err != nil {
			t.Fatalf("%s extraction: %v", tc.name, err)
		}
		resolveRustFixtureRoots(result.Nodes)
		graph_testutil.MaterializeParserNodes(result.Nodes)
		if err := store.AddBatchContext(context.Background(), result.Nodes, result.Edges); err != nil {
			t.Fatalf("%s persist: %v", tc.name, err)
		}
	}

	findings, _, _, err := NewResolver(store).Resolve(context.Background(), toolscontract.FindEntrypointsRequest{IncludeModules: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != len(tests) {
		t.Fatalf("findings = %d, want %d: %+v", len(findings), len(tests), findings)
	}
	byFile := make(map[string]toolscontract.EntrypointFinding, len(findings))
	for _, finding := range findings {
		byFile[finding.Node.FilePath] = finding
	}
	for _, tc := range tests {
		finding, ok := byFile[tc.file]
		if !ok {
			t.Errorf("%s entrypoint not found", tc.file)
			continue
		}
		if finding.Category != tc.category || !containsString(finding.Kinds, tc.kind) {
			t.Errorf("%s finding = category %q, kinds %v; want category %q, kind %q", tc.file, finding.Category, finding.Kinds, tc.category, tc.kind)
		}
	}
}

// resolveRustFixtureRoots resolves parser markers for fixtures that intentionally bypass Indexer.
func resolveRustFixtureRoots(nodes []*basetypes.Node) {
	for _, node := range nodes {
		if node == nil || node.Language != basetypes.LanguageRust {
			continue
		}
		_, logicalPath := indexerlanguage.ResolveRustCodeUnit(node)
		boundaries := callable.AccessBoundaries(node)
		for index := range boundaries {
			if boundaries[index].Scope == basetypes.AccessScopeDirectorySubtree {
				boundaries[index].Root = indexerlanguage.ResolveRustAccessRoot(node, logicalPath, boundaries[index].Root)
			}
		}
		callable.SetAccessBoundaries(node, boundaries)
	}
}

func TestResolverIgnoresArbitraryMainInNonMainLanguages(t *testing.T) {
	tests := []struct {
		file    string
		source  string
		extract func() basetypes.Extractor
	}{
		{"lib.js", "function main() {}", func() basetypes.Extractor { return javascript.NewJavaScriptExtractor() }},
		{"lib.ts", "function main() {}", func() basetypes.Extractor { return typescript.NewTypeScriptExtractor() }},
		{"lib.php", "<?php function main() {}", func() basetypes.Extractor { return php.NewPHPExtractor() }},
		{"lib.py", "def main():\n    pass\n", func() basetypes.Extractor { return python.NewPythonExtractor() }},
	}
	store := graph_memory.New()
	for _, tc := range tests {
		extractor := tc.extract()
		if closer, ok := extractor.(io.Closer); ok {
			t.Cleanup(func() { _ = closer.Close() })
		}
		result, err := extractor.Extract(tc.file, []byte(tc.source), nil)
		if err != nil {
			t.Fatalf("%s extraction: %v", tc.file, err)
		}
		graph_testutil.MaterializeParserNodes(result.Nodes)
		if err := store.AddBatchContext(context.Background(), result.Nodes, result.Edges); err != nil {
			t.Fatalf("%s persist: %v", tc.file, err)
		}
	}
	findings, _, _, err := NewResolver(store).Resolve(context.Background(), toolscontract.FindEntrypointsRequest{IncludeModules: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("arbitrary main findings = %+v, want none", findings)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
