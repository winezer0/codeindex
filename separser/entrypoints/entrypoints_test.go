package entrypoints

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestDetectAlembicRequiresMigrationPath(t *testing.T) {
	tests := []struct {
		name    string
		relPath string
		want    int
	}{
		{name: "migration path", relPath: "migrations/versions/001_init.py", want: 3},
		{name: "business path", relPath: "service/upgrade_tools.py", want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nodes := []*basetypes.Node{
				node("file", basetypes.KindFile, "001_init.py", "python"),
				node("upgrade", basetypes.KindFunction, "upgrade", "python"),
				node("downgrade", basetypes.KindFunction, "downgrade", "python"),
			}

			got := detectForTest(tc.relPath, "python", nil, nodes, nil).count
			require.Equal(t, tc.want, got)
			if tc.want == 0 {
				require.False(t, IsEntryPoint(nodes[0]))
				return
			}
			require.Equal(t, "alembic:migration", EntryPointKind(nodes[0]))
		})
	}
}

func TestDetectNextJSClassifiesPagesAPIByPosition(t *testing.T) {
	tests := []struct {
		name    string
		relPath string
		want    string
	}{
		{name: "pages api directory", relPath: "pages/api/users.ts", want: "nextjs:api"},
		{name: "page named api", relPath: "pages/users/api.ts", want: "nextjs:page"},
		{name: "app route", relPath: "src/app/users/route.ts", want: "nextjs:route"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nodes := []*basetypes.Node{
				node("file", basetypes.KindFile, tc.relPath, "typescript"),
				node("gssp", basetypes.KindFunction, "getServerSideProps", "typescript"),
			}

			got := detectForTest(tc.relPath, "typescript", nil, nodes, nil).count
			require.Equal(t, 2, got)
			require.Equal(t, tc.want, EntryPointKind(nodes[0]))
			require.Equal(t, tc.want, EntryPointKind(nodes[1]))
			require.NotContains(t, nodes[0].Meta, "entry_point_kind")
		})
	}
}

func TestDetectASPNetUsesSourceHintWhenProvided(t *testing.T) {
	tests := []struct {
		name string
		src  []byte
		want int
	}{
		{name: "aspnet host", src: []byte("var builder = WebApplication.CreateBuilder(args);"), want: 2},
		{name: "console program", src: []byte("Console.WriteLine(\"hello\");"), want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nodes := []*basetypes.Node{
				node("file", basetypes.KindFile, "Program.cs", "csharp"),
				node("main", basetypes.KindFunction, "Main", "csharp"),
			}

			got := detectForTest("Program.cs", "csharp", tc.src, nodes, nil).count
			require.Equal(t, tc.want, got)
		})
	}
}

func TestDetectJavaUsesCanonicalAnnotationNodes(t *testing.T) {
	class := node("class", basetypes.KindType, "UserController", basetypes.LanguageJava)
	method := node("method", basetypes.KindMethod, "getUsers", basetypes.LanguageJava)
	rest := annotationNode("RestController")
	get := annotationNode("GetMapping")
	nodes := []*basetypes.Node{class, method, rest, get}
	edges := []*basetypes.Edge{
		{From: class.ID, To: rest.ID, Kind: basetypes.EdgeAnnotated},
		{From: method.ID, To: get.ID, Kind: basetypes.EdgeAnnotated},
	}

	got := detectForTest("src/main/java/UserController.java", "java", nil, nodes, edges).count

	require.Equal(t, 2, got)
	require.Equal(t, "spring:controller", EntryPointKind(class))
	require.Equal(t, "spring:handler", EntryPointKind(method))
}

func TestDetectAddsFrameworkEntryEdges(t *testing.T) {
	file := node("file", basetypes.KindFile, "pages/api/users.ts", "typescript")
	handler := node("gssp", basetypes.KindFunction, "getServerSideProps", "typescript")
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{file, handler}}

	first := Detect("pages/api/users.ts", "typescript", nil, result)
	second := Detect("pages/api/users.ts", "typescript", nil, result)

	require.Equal(t, 2, first)
	require.Equal(t, 0, second)
	requireEntryEdge(t, result, file, "nextjs:api")
	requireEntryEdge(t, result, handler, "nextjs:api")
	require.Len(t, frameworkEntryEdges(result), 2)
	require.Len(t, runtimeNodes(result), 1)
}

func TestDetectKeepsMultipleEntryPointKindsIdempotently(t *testing.T) {
	method := node("method", basetypes.KindMethod, "setup", basetypes.LanguageJava)
	testAnno := annotationNode("Test")
	beforeAnno := annotationNode("BeforeEach")
	nodes := []*basetypes.Node{method, testAnno, beforeAnno}
	edges := []*basetypes.Edge{
		{From: method.ID, To: testAnno.ID, Kind: basetypes.EdgeAnnotated},
		{From: method.ID, To: beforeAnno.ID, Kind: basetypes.EdgeAnnotated},
	}

	result := &basetypes.ExtractionResult{Nodes: nodes, Edges: edges}
	first := Detect("src/test/java/UserControllerTest.java", "java", nil, result)
	second := Detect("src/test/java/UserControllerTest.java", "java", nil, result)

	require.Equal(t, 1, first)
	require.Equal(t, 0, second)
	require.Equal(t, "junit:test", EntryPointKind(method))
	require.Equal(t, []string{"junit:test", "junit:fixture"}, EntryPointKinds(method))
	requireEntryEdge(t, result, method, "junit:test")
	requireEntryEdge(t, result, method, "junit:fixture")
}

func TestEntryPointHelpersUseKindsOnly(t *testing.T) {
	tests := []struct {
		name  string
		node  *basetypes.Node
		kind  string
		kinds []string
	}{
		{name: "nil node"},
		{
			name:  "string metadata",
			node:  &basetypes.Node{Meta: map[string]any{MetaEntryKinds: "nextjs:page"}},
			kind:  "nextjs:page",
			kinds: []string{"nextjs:page"},
		},
		{
			name:  "mixed metadata",
			node:  &basetypes.Node{Meta: map[string]any{MetaEntryKinds: []any{" spring:handler ", "", "spring:handler", "junit:test"}}},
			kind:  "spring:handler",
			kinds: []string{"spring:handler", "junit:test"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.kind != "", IsEntryPoint(tc.node))
			require.Equal(t, tc.kind, EntryPointKind(tc.node))
			require.Equal(t, tc.kinds, EntryPointKinds(tc.node))
		})
	}
}

func TestRegisterAddsCustomDetector(t *testing.T) {
	restore := preserveRegistry()
	defer restore()
	Register(nil)
	Register(customDetector{})
	nodes := []*basetypes.Node{node("file", basetypes.KindFile, "main.go", "go")}

	first := detectForTest("main.go", "go", nil, nodes, nil).count
	second := detectForTest("main.go", "go", nil, nodes, nil).count

	require.Equal(t, 1, first)
	require.Equal(t, 0, second)
	require.Equal(t, "custom:go", EntryPointKind(nodes[0]))
}

func TestDetectSkipsUnsupportedLanguageAndInvalidNextPath(t *testing.T) {
	tests := []struct {
		name string
		path string
		lang string
	}{
		{name: "unsupported language", path: "main.go", lang: "go"},
		{name: "next invalid extension", path: "pages/index.css", lang: "typescript"},
		{name: "next outside app pages", path: "src/routes/index.ts", lang: "typescript"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nodes := []*basetypes.Node{node("file", basetypes.KindFile, tc.path, tc.lang)}
			require.Equal(t, 0, detectForTest(tc.path, tc.lang, nil, nodes, nil).count)
			require.False(t, IsEntryPoint(nodes[0]))
		})
	}
}

func TestDetectJavaLegacyAnnotationFallback(t *testing.T) {
	method := node("method", basetypes.KindMethod, "handle", basetypes.LanguageJava)
	edges := []*basetypes.Edge{
		{From: method.ID, To: "annotation::java::GET", Kind: basetypes.EdgeAnnotated},
	}

	got := detectForTest("src/main/java/Resource.java", "java", nil, []*basetypes.Node{method}, edges).count

	require.Equal(t, 1, got)
	require.Equal(t, "jaxrs:handler", EntryPointKind(method))
}

func TestDetectASPNetWithoutSourceKeepsCompatibility(t *testing.T) {
	nodes := []*basetypes.Node{
		node("file", basetypes.KindFile, "Program.cs", "csharp"),
		node("configure", basetypes.KindMethod, "Configure", "csharp"),
	}

	got := detectForTest("Program.cs", "csharp", nil, nodes, nil).count

	require.Equal(t, 2, got)
	require.Equal(t, "aspnet:host", EntryPointKind(nodes[0]))
	require.Equal(t, "aspnet:host", EntryPointKind(nodes[1]))
}

type customDetector struct{}

func (customDetector) Supports(lang string) bool {
	return lang == "go"
}

func (customDetector) Detect(input Input) int {
	count := 0
	for _, n := range input.Result.Nodes {
		if addEntryPoint(input, n, "custom:go") {
			count++
		}
	}
	return count
}

func preserveRegistry() func() {
	registryMu.Lock()
	old := registry
	registry = defaultDetectors()
	registryMu.Unlock()
	return func() {
		registryMu.Lock()
		registry = old
		registryMu.Unlock()
	}
}

type detectResult struct {
	count  int
	result *basetypes.ExtractionResult
}

func detectForTest(relPath, lang string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) detectResult {
	result := &basetypes.ExtractionResult{Nodes: nodes, Edges: edges}
	return detectResult{count: Detect(relPath, lang, src, result), result: result}
}

func node(id string, kind basetypes.NodeKind, name, lang string) *basetypes.Node {
	n := &basetypes.Node{
		ID:       id,
		Kind:     kind,
		Name:     name,
		FilePath: name,
		Language: lang,
	}
	n.InitID()
	return n
}

func annotationNode(name string) *basetypes.Node {
	id := basetypes.ToNode{
		NodeKind:   basetypes.KindType,
		Name:       name,
		QualName:   "annotation",
		Language:   basetypes.LanguageJava,
		IsResolved: true,
	}.ToNodeID()
	return &basetypes.Node{
		ID:       id,
		Kind:     basetypes.KindType,
		Name:     name,
		Language: basetypes.LanguageJava,
		Meta: map[string]any{
			basetypes.MetaKind:      basetypes.SubKindAnnotation,
			basetypes.MetaSynthetic: true,
		},
	}
}

func requireEntryEdge(t *testing.T, result *basetypes.ExtractionResult, target *basetypes.Node, kind string) {
	t.Helper()
	for _, edge := range result.Edges {
		if edge == nil || edge.Kind != basetypes.EdgeFrameworkEntry {
			continue
		}
		if edge.To != target.ID || len(edge.Vias) != 1 || edge.Vias[0] != basetypes.ViaFrameworkEntry {
			continue
		}
		if got, ok := edge.Meta[MetaEntryKinds].([]string); ok && len(got) == 1 && got[0] == kind {
			return
		}
	}
	require.Failf(t, "missing framework entry edge", "target=%s kind=%s", target.ID, kind)
}

func frameworkEntryEdges(result *basetypes.ExtractionResult) []*basetypes.Edge {
	var out []*basetypes.Edge
	for _, edge := range result.Edges {
		if edge != nil && edge.Kind == basetypes.EdgeFrameworkEntry {
			out = append(out, edge)
		}
	}
	return out
}

func runtimeNodes(result *basetypes.ExtractionResult) []*basetypes.Node {
	var out []*basetypes.Node
	for _, n := range result.Nodes {
		if n != nil && n.Kind == basetypes.KindEvent && n.Meta[basetypes.MetaSynthetic] == true {
			out = append(out, n)
		}
	}
	return out
}
