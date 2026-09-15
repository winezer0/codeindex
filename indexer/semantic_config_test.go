package indexer

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/tsmgr"
)

// TestSemanticConfigFor verifies IndexConfig provider projections.
func TestSemanticConfigFor(t *testing.T) {
	cases := []struct {
		name             string
		enableLSP        bool
		enableSCIP       bool
		enableGoAnalysis bool
		wantLSP          bool
		wantSCIP         bool
		wantGoAnalysis   bool
	}{
		{name: "all providers enabled", enableLSP: true, enableSCIP: true, enableGoAnalysis: true, wantLSP: true, wantSCIP: true, wantGoAnalysis: true},
		{name: "lsp disabled", enableLSP: false, enableSCIP: true, enableGoAnalysis: true, wantLSP: false, wantSCIP: true, wantGoAnalysis: true},
		{name: "scip disabled", enableLSP: true, enableSCIP: false, enableGoAnalysis: true, wantLSP: true, wantSCIP: false, wantGoAnalysis: true},
		{name: "go analysis disabled", enableLSP: true, enableSCIP: true, enableGoAnalysis: false, wantLSP: true, wantSCIP: true, wantGoAnalysis: false},
		{name: "lsp and scip disabled", enableLSP: false, enableSCIP: false, enableGoAnalysis: true, wantLSP: false, wantSCIP: false, wantGoAnalysis: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableLSP = tc.enableLSP
			cfg.EnableSCIP = tc.enableSCIP
			cfg.EnableGoAnalysis = tc.enableGoAnalysis
			semanticCfg := semanticConfigFor(cfg)
			require.Equal(t, tc.wantLSP, len(semanticCfg.LSP) > 0)
			require.Equal(t, tc.wantSCIP, len(semanticCfg.SCIP) > 0)
			require.Equal(t, tc.wantGoAnalysis, len(semanticCfg.GoAnalysis) > 0)
			if tc.wantGoAnalysis {
				require.True(t, semanticCfg.GoAnalysis[0].IncludeTests)
			}
		})
	}
}

// TestNew_SkipsSemanticManagerWhenDisabled verifies the positive master switch.
func TestNew_SkipsSemanticManagerWhenDisabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableSemanticPhase = false
	idx, err := New(graph_memory.New(), tsmgr.NewRegistry(), cfg, nil)
	require.NoError(t, err)
	require.Nil(t, idx.SemanticMgr())
	require.NoError(t, idx.Close())
}

// TestDefaultConfigEnablesSemanticEnrichment verifies the public default contract.
func TestDefaultConfigEnablesSemanticEnrichment(t *testing.T) {
	require.True(t, DefaultConfig().EnableSemanticPhase)
}
