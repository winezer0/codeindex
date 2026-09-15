package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestGoValueOriginResolutionWithoutFullFlow verifies that receiver resolution does not depend on Full Value Flow.
func TestGoValueOriginResolutionWithoutFullFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file Go value-origin indexing fixture in short mode")
	}
	tests := []struct {
		name    string
		options pipeline.ExtractOptions
	}{
		{name: "base value flow", options: pipeline.DefaultExtractOptions()},
		{name: "full value flow", options: pipeline.FullValueFlowOptions()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.ParserOptions = tt.options
			graph, _, result := IndexVulnDemoFixture(t, "go-value-origin", cfg)
			require.Empty(t, result.FailedFiles, "index errors: %+v", result.Errors)
			calls := graph_testutil.AllEdges(t, context.Background(), graph)
			resolved := map[int]bool{}
			for _, edge := range calls {
				if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "app/app.go" {
					continue
				}
				target := basetypes.ToNodeFromID(edge.To)
				if target.Name == "Write" {
					resolved[edge.Line] = target.IsResolved
					require.Equal(t, "model", target.PkgName)
					require.Equal(t, "Writer", target.TypeName)
				}
			}
			require.Equal(t, map[int]bool{6: true, 11: true, 16: true, 20: true}, resolved)
		})
	}
}
