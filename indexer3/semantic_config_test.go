package indexer3

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// TestSemanticConfigFor ?? IndexConfig ??? Provider ??????
func TestSemanticConfigFor(t *testing.T) {
	cases := []struct {
		name       string
		enableLSP  bool
		enableSCIP bool
		wantLSP    bool
		wantSCIP   bool
	}{
		{name: "all providers enabled", enableLSP: true, enableSCIP: true, wantLSP: true, wantSCIP: true},
		{name: "lsp disabled", enableLSP: false, enableSCIP: true, wantLSP: false, wantSCIP: true},
		{name: "scip disabled", enableLSP: true, enableSCIP: false, wantLSP: true, wantSCIP: false},
		{name: "lsp and scip disabled", enableLSP: false, enableSCIP: false, wantLSP: false, wantSCIP: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableLSP = tc.enableLSP
			cfg.EnableSCIP = tc.enableSCIP

			semanticCfg := semanticConfigFor(cfg)
			require.Equal(t, tc.wantLSP, len(semanticCfg.LSP) > 0)
			require.Equal(t, tc.wantSCIP, len(semanticCfg.SCIP) > 0)
		})
	}
}

// TestNew_SkipsSemanticManagerWhenDisabled ??????????????????
func TestNew_SkipsSemanticManagerWhenDisabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DisableSemanticEnrichment = true

	idx, err := New(graph_memory.New(), tsmgr.NewRegistry(), cfg, zap.NewNop())
	require.NoError(t, err)
	require.Nil(t, idx.SemanticMgr())
	require.NoError(t, idx.Close())
}
