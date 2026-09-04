package enrich

import (
	"context"
	"testing"

	moduleenrich "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/parser/basetypes"
)

func TestRunMaterializesModuleSpec(t *testing.T) {
	g := graph_memory.New()
	_, err := Run(Input{
		Context: context.Background(),
		Graph:   g,
		ManifestSpecs: []moduleenrich.ManifestSpecGroup{{
			FilePath: "go.mod",
			Specs: []manifest.Spec{{
				Ecosystem: "go",
				Path:      "github.com/acme/lib",
				Version:   "v1.2.3",
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range graph_testutil.AllNodes(t, context.Background(), g) {
		if node.Kind == basetypes.KindModule && node.Meta[basetypes.MetaPath] == "github.com/acme/lib" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("module spec was not materialized")
	}
	for _, node := range graph_testutil.AllNodes(t, context.Background(), g) {
		if node.Kind == basetypes.KindFile && node.Name == "." && node.FilePath == "" {
			t.Fatalf("empty manifest anchor was materialized: %+v", node)
		}
	}
}
