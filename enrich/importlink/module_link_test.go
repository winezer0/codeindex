package importlink

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/parser/basetypes"
)

func TestLinkModuleImportsLongestPrefix(t *testing.T) {
	g := graph_memory.New()
	addImportNode(g, "pkg/a.go::import::github.com/spf13/cobra", "pkg/a.go", "github.com/spf13/cobra")
	addImportNode(g, "pkg/b.go::import::github.com/spf13/cobra/doc", "pkg/b.go", "github.com/spf13/cobra/doc")
	addImportNode(g, "pkg/c.go::import::own/internal/foo", "pkg/c.go", "own/internal/foo")

	specs := []manifest.Spec{
		{Ecosystem: "go", Path: "github.com/spf13/cobra", Version: "v1.0.0"},
		{Ecosystem: "go", Path: "go.uber.org/zap", Version: "v1.27.1"},
	}

	emitted := LinkModuleImports(g, specs, "own")

	if emitted != 2 {
		t.Fatalf("expected 2 edges, got %d", emitted)
	}
	wantTo := manifest.ModuleNodeID("go", "github.com/spf13/cobra", "v1.0.0")
	if got := countEdgesTo(g.AllEdges(), wantTo); got != 2 {
		t.Fatalf("expected 2 edges to %q, got %d", wantTo, got)
	}
}

func TestLinkModuleImportsPrefersLongerSpec(t *testing.T) {
	g := graph_memory.New()
	addImportNode(g, "f::import::github.com/foo/bar/v2/sub", "f.go", "github.com/foo/bar/v2/sub")
	specs := []manifest.Spec{
		{Ecosystem: "go", Path: "github.com/foo/bar", Version: "v1.0.0"},
		{Ecosystem: "go", Path: "github.com/foo/bar/v2", Version: "v2.1.0"},
	}

	if got := LinkModuleImports(g, specs, ""); got != 1 {
		t.Fatalf("expected 1 edge, got %d", got)
	}
	wantTo := manifest.ModuleNodeID("go", "github.com/foo/bar/v2", "v2.1.0")
	if got := countEdgesTo(g.AllEdges(), wantTo); got != 1 {
		t.Fatalf("expected edge to %q, got %d", wantTo, got)
	}
}

func TestLinkModuleImportsSkipsWhenNoMatch(t *testing.T) {
	g := graph_memory.New()
	addImportNode(g, "f::import::stdlib", "f.go", "fmt")
	specs := []manifest.Spec{{Ecosystem: "go", Path: "github.com/foo/bar"}}

	if got := LinkModuleImports(g, specs, ""); got != 0 {
		t.Fatalf("expected no edges, got %d", got)
	}
}

func addImportNode(g *graph_memory.Graph, id, filePath, importPath string) {
	g.AddNode(&basetypes.Node{
		ID:       id,
		Kind:     basetypes.KindImport,
		FilePath: filePath,
		Meta:     map[string]any{basetypes.MetaPath: importPath},
	})
}

func countEdgesTo(edges []*basetypes.Edge, target string) int {
	count := 0
	for _, edge := range edges {
		if edge.Kind == basetypes.EdgeDependsOnModule && edge.To == target {
			count++
		}
	}
	return count
}
