package testdata_indexer_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexer_PHPNewReceiverDoesNotResolveToSiblingOverride(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	absRoot := filepath.Join(repoRoot, "testdata", "php")
	edges, _, _, _, _, _, _, _ := indexerRun(t, absRoot)

	require.False(t, hasPHPRunTarget(edges, "InterfaceImpl"),
		"FuncCall.php:11 must not resolve new VulnChild()->run() to InterfaceImpl.run; calls at site: %s",
		phpFuncCallDump(edges))
	require.True(t, hasPHPRunTarget(edges, "VulnChild"),
		"FuncCall.php:11 should resolve new VulnChild()->run() to VulnChild.run; calls at site: %s",
		phpFuncCallDump(edges))
}

func hasPHPRunTarget(edges []*basetypes.Edge, typeName string) bool {
	for _, edge := range edges {
		if !sameEdgeLocation(edge, "FuncCall.php", 11) || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if target.TypeName == typeName && targetSymbolName(target) == "run" {
			return true
		}
	}
	return false
}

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
