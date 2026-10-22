package modulelink

import (
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

func TestBuildGraphArtifacts(t *testing.T) {
	specs := []manifest.Spec{
		{Ecosystem: "go", Path: "github.com/foo/bar", Version: "v1.0.0", Line: 5},
		{Ecosystem: "go", Path: "github.com/foo/bar", Version: "v1.0.0", Line: 6},
		{Ecosystem: "go", Path: "go.uber.org/zap", Version: "v1.27.1", Indirect: true, Line: 7},
	}
	nodes, edges := BuildGraphArtifacts("go.mod", specs, nil)
	if len(nodes) != 3 {
		t.Fatalf("expected manifest plus 2 unique nodes, got %d", len(nodes))
	}
	if len(edges) != 3 {
		t.Fatalf("expected 3 edges, got %d", len(edges))
	}
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeDependsOnModule || basetypes.ToNodeFromID(edge.From).NodeKind != basetypes.KindFile {
			t.Fatalf("unexpected edge: %+v", edge)
		}
	}
	if !hasIndirectModule(nodes, "go.uber.org/zap") {
		t.Fatal("expected zap module with indirect metadata")
	}
}

// TestBuildGraphArtifactsUsesImportOwnership keeps module nodes aligned with import facts.
func TestBuildGraphArtifactsUsesImportOwnership(t *testing.T) {
	for _, tt := range []struct {
		name string
		pc   *basetypes.ParserContext
		want basetypes.ModuleClass
	}{
		{name: "unknown without context"},
		{name: "declared dependency", pc: &basetypes.ParserContext{Module: &basetypes.ModuleContext{Dependencies: map[string]string{"example.com/lib": "v1.0.0"}}}, want: basetypes.ModuleDependency},
		{name: "known local package", pc: &basetypes.ParserContext{Module: &basetypes.ModuleContext{WorkspacePkgs: map[string]bool{"example.com/lib": true}}}, want: basetypes.ModuleLocalProject},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spec := manifest.Spec{Ecosystem: "go", Path: "example.com/lib", Version: "v1.0.0"}
			nodes, _ := BuildGraphArtifacts("go.mod", []manifest.Spec{spec}, tt.pc)
			require.Equal(t, tt.want, nodes[1].ModuleClass)
			require.Equal(t, "go.mod", nodes[1].FilePath)
			require.Equal(t, basetypes.ModuleUnknown, nodes[0].ModuleClass)
		})
	}
}

func TestBuildGraphArtifactsRejectsEmptyManifestPath(t *testing.T) {
	nodes, edges := BuildGraphArtifacts("", []manifest.Spec{{
		Ecosystem: "go",
		Path:      "github.com/foo/bar",
	}}, nil)
	if len(nodes) != 0 || len(edges) != 0 {
		t.Fatalf("empty manifest path produced graph artifacts: nodes=%v edges=%v", nodes, edges)
	}
}
func TestBuildWorkspaceArtifacts(t *testing.T) {
	manifestData := &workspace.WorkspaceManifest{
		Ecosystem:    workspace.WorkspaceNPM,
		ManifestPath: "package.json",
	}
	members := []workspace.WorkspaceMember{
		{ManifestPath: "packages/b/package.json", Dir: "packages/b"},
		{ManifestPath: "packages/a/package.json", Dir: "packages/a"},
	}
	root, edges := BuildWorkspaceArtifacts(manifestData, members)
	if root == nil || root.ID != "pkgws::npm:." || root.Kind != basetypes.KindPackage {
		t.Fatalf("unexpected workspace root: %+v", root)
	}
	if len(edges) != 2 {
		t.Fatalf("expected 2 edges, got %d", len(edges))
	}
	got := []string{edges[0].To, edges[1].To}
	sort.Strings(got)
	if basetypes.ToNodeFromID(got[0]).NodeKind != basetypes.KindFile || basetypes.ToNodeFromID(got[1]).NodeKind != basetypes.KindFile {
		t.Fatalf("unexpected targets: %v", got)
	}
}
func hasIndirectModule(nodes []*basetypes.Node, path string) bool {
	for _, node := range nodes {
		if node.Meta[basetypes.MetaPath] != path {
			continue
		}
		value, _ := node.Meta[basetypes.MetaIndirect].(bool)
		return value
	}
	return false
}
