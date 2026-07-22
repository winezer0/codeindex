package testdata_indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

type forbiddenEdgeCase struct {
	name       string
	dir        string
	sourceFile string
	line       int
	kind       basetypes.EdgeKind
	targetName string
	targetType string
}

// TestIndexer_KnownWrongEdgesDoNotRegress verifies that historically incorrect edges do not regress.
func TestIndexer_KnownWrongEdgesDoNotRegress(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	cases := []forbiddenEdgeCase{
		{name: "go interface dispatch avoids sibling child", dir: "go", sourceFile: "func_call.go", line: 16, kind: basetypes.EdgeCalls, targetName: "Run", targetType: "VulnChild"},
		{name: "java runtime avoids local parent", dir: "java", sourceFile: "common/VulnParent.java", line: 6, kind: basetypes.EdgeCalls, targetName: "exec", targetType: "VulnParent"},
		{name: "kotlin runtime avoids local parent", dir: "kotlin", sourceFile: "common/VulnParent.kt", line: 5, kind: basetypes.EdgeCalls, targetName: "exec", targetType: "VulnParent"},
		{name: "php new receiver avoids sibling impl", dir: "php", sourceFile: "FuncCall.php", line: 11, kind: basetypes.EdgeCalls, targetName: "run", targetType: "InterfaceImpl"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edges, _, _, _, _, _, _, _ := indexerRun(t, filepath.Join(repoRoot, "testdata", tc.dir))
			require.False(t, hasForbiddenTarget(edges, tc), "forbidden edge found: %s", dumpEdgesAt(edges, tc.sourceFile, tc.line, tc.kind))
		})
	}
}

// TestIndexer_InheritanceEdgesHaveNoUnresolvedDuplicates ??????????????????
func TestIndexer_InheritanceEdgesHaveNoUnresolvedDuplicates(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	cases := []struct {
		name       string
		dir        string
		sourceFile string
		line       int
		kind       basetypes.EdgeKind
		targetName string
	}{
		{name: "ts interface impl extends child", dir: "ts", sourceFile: "cmd_exec/InterfaceImpl.ts", line: 4, kind: basetypes.EdgeExtends, targetName: "VulnChild"},
		{name: "ts interface impl implements runner", dir: "ts", sourceFile: "cmd_exec/InterfaceImpl.ts", line: 4, kind: basetypes.EdgeImplements, targetName: "VulnRunner"},
		{name: "php interface impl extends child", dir: "php", sourceFile: "cmd_exec/InterfaceImpl.php", line: 6, kind: basetypes.EdgeExtends, targetName: "VulnChild"},
		{name: "php interface impl implements runner", dir: "php", sourceFile: "cmd_exec/InterfaceImpl.php", line: 6, kind: basetypes.EdgeImplements, targetName: "VulnRunner"},
		{name: "python interface impl extends child", dir: "python", sourceFile: "cmd_exec/interface_impl.py", line: 3, kind: basetypes.EdgeExtends, targetName: "VulnChild"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edges, _, _, _, _, _, _, _ := indexerRun(t, filepath.Join(repoRoot, "testdata", tc.dir))
			resolved, unresolved := countRelationTargets(edges, tc.sourceFile, tc.line, tc.kind, tc.targetName)
			require.Equal(t, 1, resolved, "expected one resolved relation; edges: %s", dumpEdgesAt(edges, tc.sourceFile, tc.line, tc.kind))
			require.Zero(t, unresolved, "unresolved duplicate relation should be removed; edges: %s", dumpEdgesAt(edges, tc.sourceFile, tc.line, tc.kind))
		})
	}
}

func hasForbiddenTarget(edges []*basetypes.Edge, tc forbiddenEdgeCase) bool {
	for _, edge := range edges {
		if !sameEdgeLocation(edge, tc.sourceFile, tc.line) || edge.Kind != tc.kind {
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if targetSymbolName(target) == tc.targetName && target.TypeName == tc.targetType {
			return true
		}
	}
	return false
}

func countRelationTargets(edges []*basetypes.Edge, sourceFile string, line int, kind basetypes.EdgeKind, targetName string) (resolved, unresolved int) {
	for _, edge := range edges {
		if !sameEdgeLocation(edge, sourceFile, line) || edge.Kind != kind {
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if targetSymbolName(target) != targetName {
			continue
		}
		if basetypes.IsUnresolvedTarget(edge.To) || !target.IsResolved {
			unresolved++
			continue
		}
		resolved++
	}
	return resolved, unresolved
}

func dumpEdgesAt(edges []*basetypes.Edge, sourceFile string, line int, kind basetypes.EdgeKind) string {
	var out []string
	for _, edge := range edges {
		if !sameEdgeLocation(edge, sourceFile, line) || edge.Kind != kind {
			continue
		}
		out = append(out, edge.To)
	}
	return strings.Join(out, " | ")
}
