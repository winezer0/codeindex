package testdata_indexer_test

import (
	"fmt"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexer_CallableFallbackAllLanguages audits the fallback delta for every supported language fixture.
func TestIndexer_CallableFallbackAllLanguages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full multi-language callable fallback A/B indexing audit in short mode")
	}
	for _, testCase := range allLangTestCases() {
		if !testCase.Supported {
			continue
		}
		t.Run(testCase.Name, func(t *testing.T) {
			enabled := newTestdataIndexerConfig()
			enabled.EnableStdlibCallableFallback = true
			enabledEdges, _, _, _, _, enabledFailed, _, _ := indexerRunWithConfig(t, easyFixturePath(testCase.Dir), enabled)
			disabled := newTestdataIndexerConfig()
			disabled.EnableStdlibCallableFallback = false
			disabledEdges, _, _, _, _, disabledFailed, _, _ := indexerRunWithConfig(t, easyFixturePath(testCase.Dir), disabled)
			require.Zero(t, enabledFailed)
			require.Zero(t, disabledFailed)
			require.Empty(t, callableFallbackEdges(disabledEdges), "disabled index must not materialize fallback edges")
			for _, edge := range callableFallbackEdges(enabledEdges) {
				require.Equal(t, basetypes.EdgeCalls, edge.Kind)
				require.False(t, basetypes.IsUnresolvedTarget(edge.To))
				require.Equal(t, basetypes.ModuleStandardLibrary, edge.TargetModuleClass)
				require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceExplicitImport)
				require.NotZero(t, edge.ResolutionEvidence&basetypes.EvidenceHeuristic)
			}
			t.Logf("language=%s enabled_edges=%d disabled_edges=%d fallback_edges=%v", testCase.Name, len(enabledEdges), len(disabledEdges), fallbackEdgeSignatures(enabledEdges))
		})
	}
}

// TestIndexer_CallableFallbackGoSecCode audits the large Go fixture without Go Analysis.
func TestIndexer_CallableFallbackGoSecCode(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full go-sec-code callable fallback A/B indexing audit in short mode")
	}
	enabled := newTestdataIndexerConfig()
	enabled.EnableStdlibCallableFallback = true
	enabledEdges, _, _, _, _, enabledFailed, _, _ := indexerRunWithConfig(t, otherFixturePath("go-sec-code"), enabled)
	disabled := newTestdataIndexerConfig()
	disabled.EnableStdlibCallableFallback = false
	disabledEdges, _, _, _, _, disabledFailed, _, _ := indexerRunWithConfig(t, otherFixturePath("go-sec-code"), disabled)
	require.Zero(t, enabledFailed)
	require.Zero(t, disabledFailed)
	require.Empty(t, callableFallbackEdges(disabledEdges))
	require.NotEmpty(t, callableFallbackEdges(enabledEdges))
	require.GreaterOrEqual(t, len(enabledEdges), len(disabledEdges))
	t.Logf("fixture=go-sec-code enabled_edges=%d disabled_edges=%d fallback_edges=%v", len(enabledEdges), len(disabledEdges), fallbackEdgeSignatures(enabledEdges))
}

func callableFallbackEdges(edges []*basetypes.Edge) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0)
	for _, edge := range edges {
		if edge != nil && edge.Meta != nil && edge.Meta[basetypes.MetaCallableFallback] == true {
			result = append(result, edge)
		}
	}
	return result
}

func fallbackEdgeSignatures(edges []*basetypes.Edge) []string {
	result := make([]string, 0)
	for _, edge := range callableFallbackEdges(edges) {
		result = append(result, fmt.Sprintf("%s:%d:%s->%s", edge.SourceFile, edge.Line, edge.From, edge.To))
	}
	sort.Strings(result)
	return result
}
