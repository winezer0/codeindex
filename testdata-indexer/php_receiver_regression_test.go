package testdata_indexer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexer_PHPNewReceiverDoesNotResolveToSiblingOverride separates exact receivers from include boundaries.
func TestIndexer_PHPNewReceiverDoesNotResolveToSiblingOverride(t *testing.T) {
	absRoot := easyFixturePath("php")
	edges, _, _, _, _, _, _, _ := indexerRunWithConfig(t, absRoot, newWebUICompatibleIndexerConfig())
	confirmed := requirePHPIncludeBoundaries(t, edges)
	requireEdgeResolutionCoverage(t, "vulndemo/easy/php confirmed region", confirmed, 56, 100)
	require.False(t, hasPHPRunTarget(edges, "InterfaceImpl"),
		"FuncCall.php:11 must not resolve new VulnChild()->run() to InterfaceImpl.run; calls at site: %s",
		phpFuncCallDump(edges))
	require.True(t, hasPHPRunTarget(edges, "VulnChild"),
		"FuncCall.php:11 should resolve new VulnChild()->run() to VulnChild.run; calls at site: %s",
		phpFuncCallDump(edges))
}

// hasPHPRunTarget checks canonical PHP class identity at the constructed receiver call.
func hasPHPRunTarget(edges []*basetypes.Edge, typeName string) bool {
	for _, edge := range edges {
		if !sameEdgeLocation(edge, "FuncCall.php", 11) || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.TypeName == strings.ToLower(typeName) && targetSymbolName(target) == "run" {
			return true
		}
	}
	return false
}

// phpFuncCallDump describes constructed receiver calls when a regression fails.
func phpFuncCallDump(edges []*basetypes.Edge) string {
	var out []string
	for _, edge := range edges {
		if !sameEdgeLocation(edge, "FuncCall.php", 11) || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		out = append(out, fmt.Sprintf("%s origin=%s conf=%.2f module_class=%d state=%d meta=%v", edge.To, edge.Origin, basetypes.OriginScore(edge.Origin), edge.TargetModuleClass, edge.ResolutionState, edge.Meta))
	}
	return strings.Join(out, " | ")
}

// requirePHPIncludeBoundaries validates every excluded edge instead of lowering the quality budget.
func requirePHPIncludeBoundaries(t *testing.T, edges []*basetypes.Edge) []*basetypes.Edge {
	t.Helper()
	wants := map[int]string{7: "", 10: "runByInterface", 14: "runByChild"}
	seen := map[int]bool{}
	var confirmed []*basetypes.Edge
	for _, edge := range edges {
		if webUIEdgeResolved(edge) {
			confirmed = append(confirmed, edge)
			continue
		}
		name, exists := wants[edge.Line]
		require.True(t, exists, "unexpected unresolved edge: %+v", edge)
		require.False(t, seen[edge.Line], "duplicate include boundary: %+v", edge)
		seen[edge.Line] = true
		require.Equal(t, "index.php", edge.SourceFile)
		require.Equal(t, basetypes.EdgeCalls, edge.Kind)
		require.Equal(t, basetypes.KindFile, basetypes.ToNodeFromID(edge.From).NodeKind)
		target := basetypes.ToNodeFromID(edge.To)
		require.Equal(t, name, target.Name)
		require.Equal(t, "*", target.TypeName)
		require.False(t, target.IsResolved)
		require.Equal(t, basetypes.LexicalUnknown, edge.Meta[basetypes.MetaLexicalState])
		if edge.Line == 7 {
			require.Equal(t, basetypes.KindType, target.NodeKind)
			require.Equal(t, "funccall", edge.Meta[basetypes.MetaLexicalName])
		} else {
			require.Equal(t, basetypes.KindMethod, target.NodeKind)
			require.Equal(t, "$funcCall", edge.Meta[basetypes.MetaLexicalName])
		}
	}
	require.Len(t, seen, len(wants))
	return confirmed
}
