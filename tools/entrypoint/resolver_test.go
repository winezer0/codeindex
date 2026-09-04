package entrypoint

import (
	"context"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestFindEntrypointsUsesRouteContractForCallableClosures(t *testing.T) {
	store := graph_memory.New()
	closure := testNode("routes.cs::lambda", basetypes.KindClosure, "lambda", "routes.cs", 4)
	contract := testNode("routes.cs::GET /", basetypes.KindContract, "GET /", "routes.cs", 4)
	contract.Meta = map[string]any{basetypes.MetaContractType: basetypes.ContractHTTP, basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{closure, contract}, []*basetypes.Edge{testEdge(closure.ID, contract.ID, basetypes.EdgeProvides, 4)}); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	findings, _, _, err := NewResolver(store).Resolve(context.Background(), toolscontract.FindEntrypointsRequest{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := entrypointIDs(findings); len(got) != 1 || got[0] != contract.ID {
		t.Fatalf("entrypoints = %v, want route contract %q", got, contract.ID)
	}
	if findings[0].Evidence[0].SourceNode != closure.ID || findings[0].Category != toolscontract.EntrypointCategoryRoute {
		t.Fatalf("finding = %+v, want closure evidence and route category", findings[0])
	}
}

func TestFindEntrypointsIgnoresClosureConventionRules(t *testing.T) {
	closure := &basetypes.Node{Kind: basetypes.KindClosure, Language: basetypes.LanguageTypeScript, FilePath: "src/app/route.ts", Name: "handler"}
	if got := conventionEntrypointKind(closure); got != "" {
		t.Fatalf("conventionEntrypointKind(closure) = %q, want empty", got)
	}
}

func TestFindEntrypointsIgnoresClosureForNonRouteProvides(t *testing.T) {
	store := graph_memory.New()
	closure := testNode("worker::lambda", basetypes.KindClosure, "lambda", "worker.go", 4)
	contract := testNode("worker::custom", basetypes.KindContract, "custom", "worker.go", 4)
	contract.Meta = map[string]any{basetypes.MetaContractType: "custom", basetypes.MetaRole: string(basetypes.ContractRoleProvider)}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{closure, contract}, []*basetypes.Edge{testEdge(closure.ID, contract.ID, basetypes.EdgeProvides, 4)}); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	findings, _, _, err := NewResolver(store).Resolve(context.Background(), toolscontract.FindEntrypointsRequest{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("entrypoints = %+v, want no non-route closure entry", findings)
	}
}

func TestFindEntrypointsIncludesExplicitModuleLaunchers(t *testing.T) {
	store := graph_memory.New()
	files := []*basetypes.Node{
		{ID: "app/__main__.py", Kind: basetypes.KindFile, Name: "__main__.py", FilePath: "app/__main__.py", Language: basetypes.LanguagePython},
		{ID: "public/index.php", Kind: basetypes.KindFile, Name: "index.php", FilePath: "public/index.php", Language: basetypes.LanguagePHP},
		{ID: "src/server.ts", Kind: basetypes.KindFile, Name: "server.ts", FilePath: "src/server.ts", Language: basetypes.LanguageTypeScript},
		{ID: "src/index.ts", Kind: basetypes.KindFile, Name: "index.ts", FilePath: "src/index.ts", Language: basetypes.LanguageTypeScript},
	}
	if err := store.AddBatchContext(context.Background(), files, nil); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	findings, _, _, err := NewResolver(store).Resolve(context.Background(), toolscontract.FindEntrypointsRequest{IncludeModules: true})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := entrypointIDs(findings); len(got) != 3 || got[0] != "app/__main__.py" || got[1] != "public/index.php" || got[2] != "src/server.ts" {
		t.Fatalf("module entrypoints = %v, want explicit launchers only", got)
	}
}

func TestFindEntrypointsReportsInexactScan(t *testing.T) {
	store := graph_memory.New()
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{testNode("a", basetypes.KindFunction, "Handle", "a.go", 1), testNode("b", basetypes.KindFunction, "Other", "b.go", 1)}, nil); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	_, _, truncated, err := NewResolver(store).Resolve(context.Background(), toolscontract.FindEntrypointsRequest{ScanBudget: 1})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if !truncated {
		t.Fatal("scan should be truncated")
	}
}

func TestEntrypointRulesCoverCommonMainLanguages(t *testing.T) {
	mainNode := func(language, name string, arity int, signature string) *basetypes.Node {
		node := &basetypes.Node{Kind: basetypes.KindFunction, Language: language, Name: name, PkgName: "main", ArgCount: basetypes.ArityPtr(basetypes.ExactArity(arity))}
		if signature != "" {
			node.Meta = map[string]any{basetypes.MetaSignature: signature}
			if strings.Contains(signature, "static") {
				node.Meta[basetypes.MetaIsStatic] = true
			}
		}
		return node
	}
	for _, tc := range []struct {
		language, name string
		arity          int
		signature      string
	}{
		{basetypes.LanguageC, "main", 0, "int main(void)"},
		{basetypes.LanguageCpp, "main", 2, "int main(int argc, char** argv)"},
		{basetypes.LanguageCSharp, "Main", 1, "public static void Main(string[] args)"},
		{basetypes.LanguageGo, "main", 0, "func main()"},
		{basetypes.LanguageJava, "main", 1, "public static void main(String[] args)"},
		{basetypes.LanguageKotlin, "main", 0, "fun main()"},
		{basetypes.LanguageRust, "main", 0, "fn main()"},
	} {
		if !isMainFunction(mainNode(tc.language, tc.name, tc.arity, tc.signature)) {
			t.Errorf("isMainFunction(%q) = false, want true", tc.language)
		}
	}
	for _, language := range []string{basetypes.LanguagePHP, basetypes.LanguagePython, basetypes.LanguageTypeScript, basetypes.LanguageJavaScript} {
		if isMainFunction(mainNode(language, "main", 0, "function main()")) {
			t.Errorf("isMainFunction(%q) = true, want false", language)
		}
	}
	if isMainFunction(mainNode(basetypes.LanguageJava, "main", 1, "public void main(String[] args)")) || isMainFunction(mainNode(basetypes.LanguageC, "main", 1, "int main(int argc)")) {
		t.Fatal("invalid Java/C main signatures must not be entrypoints")
	}
	for _, language := range []string{basetypes.LanguageDart, basetypes.LanguageFSharp, basetypes.LanguageRuby, basetypes.LanguageScala, basetypes.LanguageSwift} {
		if isMainFunction(&basetypes.Node{Kind: basetypes.KindFunction, Language: language, Name: "main"}) {
			t.Errorf("isMainFunction(%q) = true, want false", language)
		}
	}
	if isMainFunction(&basetypes.Node{Kind: basetypes.KindClosure, Language: basetypes.LanguageJavaScript, Name: "main"}) || isMainFunction(&basetypes.Node{Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, PkgName: "other", Name: "main", ArgCount: basetypes.ArityPtr(basetypes.ExactArity(0))}) {
		t.Fatal("closure and non-main-package functions must not be entrypoints")
	}
}

func TestEntrypointFrameworkAndRuntimeRules(t *testing.T) {
	for _, tc := range []struct {
		node *basetypes.Node
		want string
	}{
		{&basetypes.Node{Kind: basetypes.KindFunction, Language: basetypes.LanguageTypeScript, FilePath: "src/APP/route.ts", Name: "GET"}, "nextjs:route"},
		{&basetypes.Node{Kind: basetypes.KindFunction, Language: basetypes.LanguageJavaScript, FilePath: "src/PAGES/API/users.js", Name: "handler"}, "nextjs:api"},
		{&basetypes.Node{Kind: basetypes.KindMethod, Language: basetypes.LanguageCSharp, FilePath: "Program.cs", Name: "CreateHostBuilder"}, "aspnet:host"},
	} {
		if got := conventionEntrypointKind(tc.node); got != tc.want {
			t.Fatalf("conventionEntrypointKind(%+v) = %q, want %q", tc.node, got, tc.want)
		}
	}
	for _, tc := range []struct{ annotation, want string }{{"@Scheduled", "runtime:scheduled"}, {"@TransactionalEventListener", "runtime:event"}, {"@JmsListener", "runtime:message"}, {"@CustomListener", "runtime:message"}, {"@PostConstruct", "runtime:init"}} {
		if got := runtimeAnnotationKind(tc.annotation); got != tc.want {
			t.Errorf("runtimeAnnotationKind(%q) = %q, want %q", tc.annotation, got, tc.want)
		}
	}
}

func TestIsTestNodeMultiLanguage(t *testing.T) {
	for _, tc := range []struct {
		name string
		node *basetypes.Node
		want bool
	}{
		{"go test file", &basetypes.Node{FilePath: "pkg/handler_test.go", Language: "go"}, true},
		{"go Test prefix", &basetypes.Node{FilePath: "main.go", Name: "TestHandler", Language: "go"}, true},
		{"python test function", &basetypes.Node{FilePath: "tests.py", Name: "test_handler", Language: "python"}, true},
		{"js spec file", &basetypes.Node{FilePath: "src/handler.spec.ts", Language: "typescript"}, true},
		{"js tests dir", &basetypes.Node{FilePath: "src/__tests__/handler.js", Language: "javascript"}, true},
		{"java test suffix", &basetypes.Node{FilePath: "src/HandlerTest.java", Language: "java"}, true},
		{"csharp test suffix", &basetypes.Node{FilePath: "src/HandlerTests.cs", Language: "csharp"}, true},
		{"rust test function", &basetypes.Node{FilePath: "src/lib.rs", Name: "test_handler", Language: "rust"}, true},
		{"php test suffix", &basetypes.Node{FilePath: "tests/HandlerTest.php", Language: "php"}, true},
		{"normal file", &basetypes.Node{FilePath: "src/handler.go", Name: "Handle", Language: "go"}, false},
		{"nil node", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isTestNode(tc.node); got != tc.want {
				t.Fatalf("isTestNode(%+v) = %v, want %v", tc.node, got, tc.want)
			}
		})
	}
}

func testNode(id string, kind basetypes.NodeKind, name, file string, line int) *basetypes.Node {
	return &basetypes.Node{ID: id, Kind: kind, Name: name, FilePath: file, StartLine: line, EndLine: line, Language: basetypes.LanguageGo}
}

func testEdge(from, to string, kind basetypes.EdgeKind, line int) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: kind, SourceFile: "main.go", Line: line, Origin: basetypes.OriginASTResolved}
}

func entrypointIDs(findings []toolscontract.EntrypointFinding) []string {
	ids := make([]string, 0, len(findings))
	for _, finding := range findings {
		ids = append(ids, finding.Node.ID)
	}
	return ids
}
