package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestGoVisibilityAcrossRealIndexedFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file visibility fixture in short mode")
	}
	t.Run("same package private resolves", func(t *testing.T) {
		graph, _, _ := IndexVulnDemoFixture(t, "callable-visibility/go-same-package", DefaultConfig())
		caller := requireTruthNode(t, graph, truthNode{fileSuffix: "service/caller.go", name: "Caller", kind: basetypes.KindFunction})
		target := requireTruthNode(t, graph, truthNode{fileSuffix: "service/target.go", name: "run", kind: basetypes.KindFunction})
		requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), target.ID, true)
		method := requireTruthNode(t, graph, truthNode{fileSuffix: "service/target.go", name: "hidden", kind: basetypes.KindMethod})
		requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), method.ID, true)
	})
	t.Run("cross package private stays unresolved", func(t *testing.T) {
		graph, _, _ := IndexVulnDemoFixture(t, "callable-visibility/go-cross-package", DefaultConfig())
		caller := requireTruthNode(t, graph, truthNode{fileSuffix: "client/main.go", name: "Caller", kind: basetypes.KindFunction})
		target := requireTruthNode(t, graph, truthNode{fileSuffix: "service/target.go", name: "run", kind: basetypes.KindFunction})
		requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), target.ID, false)
		method := requireTruthNode(t, graph, truthNode{fileSuffix: "service/target.go", name: "hidden", kind: basetypes.KindMethod})
		requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), method.ID, false)
	})
}

func TestCallableVisibilityAcrossLanguageFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file callable visibility fixtures in short mode")
	}
	tests := []struct {
		name, fixture, callerFile, targetFile string
		wantTarget                            bool
	}{
		{name: "c static same file", fixture: "callable-visibility/c-same-file", callerFile: "main.c", targetFile: "main.c", wantTarget: true},
		{name: "c static cross file", fixture: "callable-visibility/c-cross-file", callerFile: "caller.c", targetFile: "target.c"},
		{name: "cpp static same file", fixture: "callable-visibility/cpp-same-file", callerFile: "main.cpp", targetFile: "main.cpp", wantTarget: true},
		{name: "cpp static cross file", fixture: "callable-visibility/cpp-cross-file", callerFile: "caller.cpp", targetFile: "target.cpp"},
		{name: "kotlin private same file", fixture: "callable-visibility/kotlin-same-file", callerFile: "Main.kt", targetFile: "Main.kt", wantTarget: true},
		{name: "kotlin private cross file", fixture: "callable-visibility/kotlin-cross-file", callerFile: "Caller.kt", targetFile: "Target.kt"},
		{name: "typescript exported cross module", fixture: "callable-visibility/ts-exported", callerFile: "caller.ts", targetFile: "target.ts", wantTarget: true},
		{name: "typescript unexported cross module", fixture: "callable-visibility/ts-unexported", callerFile: "caller.ts", targetFile: "target.ts"},
		{name: "rust crate visible across modules", fixture: "callable-visibility/rust-crate-visible", callerFile: "src/main.rs", targetFile: "src/service.rs", wantTarget: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graph, _, _ := IndexVulnDemoFixture(t, tt.fixture, DefaultConfig())
			caller := requireTruthNode(t, graph, truthNode{fileSuffix: tt.callerFile, name: "Caller", kind: basetypes.KindFunction})
			target := requireTruthNode(t, graph, truthNode{fileSuffix: tt.targetFile, name: "run", kind: basetypes.KindFunction})
			requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), target.ID, tt.wantTarget)
		})
	}
}

func TestProtectedVisibilityAcrossLanguageFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file protected visibility fixtures in short mode")
	}
	tests := []struct {
		name, fixture, callerFile, callerName, targetFile, targetName string
		wantTarget                                                    bool
	}{
		{name: "java same package", fixture: "callable-visibility/java-protected-same-package", callerFile: "Caller.java", callerName: "call", targetFile: "Service.java", targetName: "run", wantTarget: true},
		{name: "java cross package non subtype", fixture: "callable-visibility/java-protected-cross-package", callerFile: "client/Caller.java", callerName: "call", targetFile: "service/Service.java", targetName: "run"},
		{name: "csharp same namespace non subtype", fixture: "callable-visibility/csharp-protected-non-subtype", callerFile: "Caller.cs", callerName: "Call", targetFile: "Service.cs", targetName: "Run"},
		{name: "php same namespace non subtype", fixture: "callable-visibility/php-protected-non-subtype", callerFile: "Caller.php", callerName: "call", targetFile: "Service.php", targetName: "run"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graph, _, _ := IndexVulnDemoFixture(t, tt.fixture, DefaultConfig())
			caller := requireTruthNode(t, graph, truthNode{fileSuffix: tt.callerFile, name: tt.callerName, kind: basetypes.KindMethod})
			target := requireTruthNode(t, graph, truthNode{fileSuffix: tt.targetFile, name: tt.targetName, kind: basetypes.KindMethod})
			requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), target.ID, tt.wantTarget)
		})
	}
}

func TestGoInternalContainerAccessAcrossFixtures(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping Go internal container access fixtures in short mode")
	}
	tests := []struct {
		name, fixture, callerFile, targetFile string
		wantTarget                            bool
	}{
		{name: "allowed parent subtree", fixture: "go-internal-access/allowed", callerFile: "app/client/main.go", targetFile: "app/internal/service/run.go", wantTarget: true},
		{name: "same project sibling rejected", fixture: "go-internal-access/sibling-rejected", callerFile: "other/client/main.go", targetFile: "app/internal/service/run.go"},
		{name: "nested internal rejected", fixture: "go-internal-access/nested-rejected", callerFile: "app/client/main.go", targetFile: "app/feature/internal/service/run.go"},
		{name: "internal underscore unrestricted", fixture: "go-internal-access/internal-underscore", callerFile: "other/client/main.go", targetFile: "app/internal_api/service/run.go", wantTarget: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			graph, _, _ := IndexVulnDemoFixture(t, tt.fixture, DefaultConfig())
			caller := requireTruthNode(t, graph, truthNode{fileSuffix: tt.callerFile, name: "Caller", kind: basetypes.KindFunction})
			target := requireTruthNode(t, graph, truthNode{fileSuffix: tt.targetFile, name: "Run", kind: basetypes.KindFunction})
			requireCallTarget(t, graph_testutil.OutEdges(t, context.Background(), graph, caller.ID), target.ID, tt.wantTarget)
		})
	}
}

func requireCallTarget(t *testing.T, edges []*basetypes.Edge, targetID string, want bool) {
	t.Helper()
	matched := false
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && edge.To == targetID {
			matched = true
		}
	}
	require.Equal(t, want, matched, "call target presence")
}
