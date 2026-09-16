package testdata_indexer_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

// TestIndexer_ResolutionModeContractAcrossLanguages verifies optional value flow preserves proven targets.
func TestIndexer_ResolutionModeContractAcrossLanguages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping repeated cross-language fixture indexing in short mode")
	}
	tests := []struct {
		name  string
		dir   string
		truth resolutionTruth
	}{
		{name: "csharp", dir: "cs", truth: resolutionTruth{file: "FuncCall.cs", line: 8, kind: basetypes.EdgeCalls, targetKind: basetypes.KindMethod, targetName: "Exec"}},
		{name: "java", dir: "java", truth: resolutionTruth{file: "FuncCall.java", line: 9, kind: basetypes.EdgeCalls, targetKind: basetypes.KindMethod, targetName: "run"}},
		{name: "python", dir: "python", truth: resolutionTruth{file: "func_call.py", line: 13, kind: basetypes.EdgeCalls, targetKind: basetypes.KindMethod, targetName: "run"}},
		{name: "typescript", dir: "ts", truth: resolutionTruth{file: "FuncCall.ts", line: 8, kind: basetypes.EdgeCalls, targetKind: basetypes.KindMethod, targetName: "exec"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			base, _, _, _, _, baseFailed, baseSkipped, _ := indexerRunWithConfig(t, easyFixturePath(test.dir), newTestdataIndexerConfig())
			require.Zero(t, baseFailed)
			require.Zero(t, baseSkipped)
			requireResolutionTruth(t, base, test.truth)
			require.Empty(t, selectionCandidateResidueSignatures(base))

			fullConfig := newTestdataIndexerConfig()
			fullConfig.ParserOptions = pipeline.FullValueFlowOptions()
			full, _, _, _, _, fullFailed, fullSkipped, _ := indexerRunWithConfig(t, easyFixturePath(test.dir), fullConfig)
			require.Zero(t, fullFailed)
			require.Zero(t, fullSkipped)
			requireResolutionTruth(t, full, test.truth)
			require.Subset(t, resolvedSemanticSignatures(full), resolvedSemanticSignatures(base))
			require.Empty(t, selectionCandidateResidueSignatures(full))
		})
	}
}

type resolutionTruth struct {
	file       string
	line       int
	kind       basetypes.EdgeKind
	targetKind basetypes.NodeKind
	targetName string
}

func requireResolutionTruth(t *testing.T, edges []*basetypes.Edge, truth resolutionTruth) {
	t.Helper()
	fileEdges := make([]string, 0)
	for _, edge := range edges {
		if edge != nil && sameFixtureFile(edge.SourceFile, truth.file) {
			fileEdges = append(fileEdges, string(edge.Kind)+":"+string(basetypes.ToNodeFromID(edge.To).NodeKind)+":"+basetypes.ToNodeFromID(edge.To).Name+":"+basetypes.ResolutionStateName(edge.ResolutionState))
		}
		if edge == nil || edge.Kind != truth.kind || edge.Line != truth.line || !sameFixtureFile(edge.SourceFile, truth.file) || !basetypes.IsResolvedEdge(edge) {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.NodeKind == truth.targetKind && target.Name == truth.targetName {
			return
		}
	}
	t.Fatalf("missing resolved truth edge %s:%d %s -> %s %s; file edges=%v", truth.file, truth.line, truth.kind, truth.targetKind, truth.targetName, fileEdges)
}

func sameFixtureFile(path, want string) bool {
	return strings.EqualFold(filepath.Base(filepath.ToSlash(path)), want)
}

func selectionCandidateResidueSignatures(edges []*basetypes.Edge) []string {
	return filteredGoEdgeSignatures(edges, func(edge *basetypes.Edge) bool {
		if edge == nil || basetypes.IsUnresolvedTarget(edge.To) || !basetypes.HasCandidateEvidence(edge) {
			return false
		}
		return basetypes.IsResolvedEdge(edge) && basetypes.HasTargetSelectionCandidateEvidence(edge)
	})
}
