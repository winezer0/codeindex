package indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestConservativeOriginalHTTPRead verifies the original unresolved Body read is discharged by an actual model edge.
func TestConservativeOriginalHTTPRead(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := routeRegistrationStore(t, backend)
			options := pipeline.FullValueFlowOptions()
			cfg := DefaultConfig()
			cfg.ParserOptions = options
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, cfg, nil)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, idx.Close()) })
			indexed, err := idx.IndexCtx(t.Context(), otherFixturePath("go-sec-code/pkg/handler/unsafe"))
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles, "%+v", indexed.Errors)
			var reads []string
			for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
				if !strings.EqualFold(filepath.Base(node.FilePath), "ssrf.go") {
					continue
				}
				diagnostics, err := basetypes.ValueFlowDiagnostics(node)
				require.NoError(t, err)
				for _, diagnostic := range diagnostics {
					require.False(t, diagnostic.Code == basetypes.GapValueDefinitionMissing && diagnostic.Line == 17 && diagnostic.Column == 30, "original diagnostic remained: %+v", diagnostic)
				}
				if node.StartLine == 17 && node.StartCol == 30 && node.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessRead {
					reads = append(reads, node.ID)
				}
			}
			require.NotEmpty(t, reads, "original read must still exist")
			modeled := false
			for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
				for _, read := range reads {
					if edge.To == read && edge.Kind == basetypes.EdgeValueFlow && edge.Meta[basetypes.MetaContentModel] == "go.net/http.response" {
						modeled = true
					}
				}
			}
			require.True(t, modeled, "diagnostic removal requires actual model evidence")
		})
	}
}
