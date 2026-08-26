package testdata_indexer_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexer_RuntimeExecDoesNotSelfResolve(t *testing.T) {
	cases := []struct {
		name       string
		dir        string
		sourceFile string
		line       int
		language   string
	}{
		{name: "java runtime exec", dir: "java", sourceFile: "common/VulnParent.java", line: 6, language: basetypes.LanguageJava},
		{name: "kotlin runtime exec", dir: "kotlin", sourceFile: "common/VulnParent.kt", line: 5, language: basetypes.LanguageKotlin},
	}

	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			absRoot := filepath.Join(repoRoot, "testdata", tc.dir)
			edges, _, _, _, _, _, _, _ := indexerRun(t, absRoot)

			require.False(t, hasRuntimeExecSelfEdge(edges, tc.sourceFile, tc.line),
				"Runtime.exec must not resolve to the local VulnParent.exec method; calls at site: %s",
				runtimeExecCallDump(edges, tc.sourceFile, tc.line))
			require.True(t, hasRuntimeExecBuiltinEdge(edges, tc.sourceFile, tc.line, tc.language),
				"Runtime.exec should resolve to a standard-library builtin node; calls at site: %s",
				runtimeExecCallDump(edges, tc.sourceFile, tc.line))
		})
	}
}

func hasRuntimeExecSelfEdge(edges []*basetypes.Edge, sourceFile string, line int) bool {
	for _, edge := range edges {
		if !sameEdgeLocation(edge, sourceFile, line) || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if target.TypeName == "VulnParent" && targetSymbolName(target) == "exec" && target.FilePath != "" {
			return true
		}
	}
	return false
}

func hasRuntimeExecBuiltinEdge(edges []*basetypes.Edge, sourceFile string, line int, language string) bool {
	for _, edge := range edges {
		if !sameEdgeLocation(edge, sourceFile, line) || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		if target.NodeKind != basetypes.KindMethod {
			continue
		}
		if target.TypeName == "Runtime" && targetSymbolName(target) == "exec" && target.Language == language {
			return true
		}
	}
	return false
}

func sameEdgeLocation(edge *basetypes.Edge, sourceFile string, line int) bool {
	if edge == nil || edge.Line != line {
		return false
	}
	return filepath.ToSlash(edge.SourceFile) == sourceFile
}

func runtimeExecCallDump(edges []*basetypes.Edge, sourceFile string, line int) string {
	var out []string
	for _, edge := range edges {
		if !sameEdgeLocation(edge, sourceFile, line) || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		out = append(out, fmt.Sprintf("%s origin=%s conf=%.2f module_class=%d state=%d meta=%v", edge.To, edge.Origin, basetypes.OriginScore(edge.Origin), edge.TargetModuleClass, edge.ResolutionState, edge.Meta))
	}
	return strings.Join(out, " | ")
}

func targetSymbolName(target basetypes.ToNode) string {
	if target.Method != "" {
		return target.Method
	}
	return target.Name
}
