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

			got := Detect(tc.relPath, "python", nodes, nil)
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

			got := Detect(tc.relPath, "typescript", nodes, nil)
			require.Equal(t, 2, got)
			require.Equal(t, tc.want, EntryPointKind(nodes[0]))
			require.Equal(t, tc.want, EntryPointKind(nodes[1]))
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

			got := DetectWithSource("Program.cs", "csharp", tc.src, nodes, nil)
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

	got := Detect("src/main/java/UserController.java", "java", nodes, edges)

	require.Equal(t, 2, got)
	require.Equal(t, "spring:controller", EntryPointKind(class))
	require.Equal(t, "spring:handler", EntryPointKind(method))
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

	first := Detect("src/test/java/UserControllerTest.java", "java", nodes, edges)
	second := Detect("src/test/java/UserControllerTest.java", "java", nodes, edges)

	require.Equal(t, 1, first)
	require.Equal(t, 0, second)
	require.Equal(t, "junit:test", EntryPointKind(method))
	require.Equal(t, []string{"junit:test", "junit:fixture"}, EntryPointKinds(method))
}

func node(id string, kind basetypes.NodeKind, name, lang string) *basetypes.Node {
	return &basetypes.Node{
		ID:       id,
		Kind:     kind,
		Name:     name,
		Language: lang,
	}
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
			basetypes.MetaKind:      "annotation",
			basetypes.MetaSynthetic: true,
		},
	}
}
