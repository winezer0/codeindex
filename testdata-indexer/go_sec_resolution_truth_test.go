package testdata_indexer_test

import (
	"fmt"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
)

type goSecTargetTruth struct {
	file     string
	line     int
	kind     basetypes.EdgeKind
	target   basetypes.NodeKind
	pkg      string
	typeName string
	name     string
}

// TestIndexer_GoSecResolutionTruth verifies exact targets that previously remained unresolved.
func TestIndexer_GoSecResolutionTruth(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping full go-sec-code exact resolution truth audit in short mode")
	}
	edges, _, _, _, _, failed, skipped, _ := indexerRunWithConfig(t, otherFixturePath("go-sec-code"), newTestdataIndexerConfig())
	require.Zero(t, failed)
	require.Zero(t, skipped)
	var unexpectedUnresolved []string
	knownUnknownField := false
	for _, edge := range edges {
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if edge.SourceFile == "pkg/handler/unsafe/untar.go" && edge.Line == 87 && edge.SourceCol == 14 && edge.Kind == basetypes.EdgeReads && target.NodeKind == basetypes.KindField && target.Name == "Filename" && edge.Meta[basetypes.MetaReceiverPath] == "file" {
			knownUnknownField = true
			continue
		}
		unexpectedUnresolved = append(unexpectedUnresolved, fmt.Sprintf("%s:%d:%d:%s:%s", edge.SourceFile, edge.Line, edge.SourceCol, edge.Kind, edge.To))
	}
	require.True(t, knownUnknownField, "unknown external return receiver must retain its field read")
	require.Empty(t, unexpectedUnresolved, "default mode must not retain other UNRS endpoints")
	require.Empty(t, resolvedCandidateSignatures(edges), "confirmed targets must not retain candidate metadata")

	truths := []goSecTargetTruth{
		{file: "pkg/core/server.go", line: 19, kind: basetypes.EdgeReads, target: basetypes.KindConstant, pkg: "github.com/gin-gonic/gin", name: "DebugMode"},
		{file: "pkg/handler/research/unzipBody.go", line: 21, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, typeName: "error", name: "Error"},
		{file: "pkg/handler/safe/proxy.go", line: 61, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, pkg: "net", typeName: "IP", name: "String"},
		{file: "pkg/handler/safe/proxy.go", line: 66, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, pkg: "net", typeName: "IP", name: "String"},
		{file: "pkg/handler/safe/proxy.go", line: 77, kind: basetypes.EdgeTypedAs, target: basetypes.KindType, pkg: "net/http", name: "net/http.Request"},
		{file: "pkg/handler/safe/proxy.go", line: 93, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, pkg: "io", typeName: "ReadCloser", name: "Close"},
		{file: "pkg/handler/safe/proxy.go", line: 112, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, typeName: "error", name: "Error"},
		{file: "pkg/handler/unsafe/ssrf.go", line: 16, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, pkg: "io", typeName: "ReadCloser", name: "Close"},
		{file: "pkg/handler/unsafe/ssrf.go", line: 17, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "net/http", typeName: "Response", name: "Body"},
		{file: "pkg/handler/unsafe/ssti.go", line: 40, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, pkg: "html/template", typeName: "Template", name: "Execute"},
		{file: "pkg/handler/unsafe/ssti.go", line: 60, kind: basetypes.EdgeCalls, target: basetypes.KindMethod, pkg: "html/template", typeName: "Template", name: "Execute"},
		{file: "pkg/handler/unsafe/ssti.go", line: 60, kind: basetypes.EdgeArgOf, target: basetypes.KindMethod, pkg: "html/template", typeName: "Template", name: "Execute"},
		{file: "pkg/handler/unsafe/untar.go", line: 58, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "archive/tar", typeName: "Header", name: "Name"},
		{file: "pkg/handler/unsafe/untar.go", line: 63, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "archive/tar", typeName: "Header", name: "Name"},
	}
	for _, truth := range truths {
		truth := truth
		t.Run(fmt.Sprintf("%s:%d:%s:%s", truth.file, truth.line, truth.kind, truth.name), func(t *testing.T) {
			require.True(t, hasGoSecTruth(edges, truth), "missing exact target %#v", truth)
		})
	}
}

// TestIndexer_GoResolutionModeMonotonicity verifies optional flow does not rewrite fast targets.
func TestIndexer_GoResolutionModeMonotonicity(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping repeated Go fixture mode-matrix indexing in short mode")
	}
	root := easyFixturePath("go")
	base, _, _, _, _, _, _, _ := indexerRunWithConfig(t, root, newTestdataIndexerConfig())
	fullConfig := newTestdataIndexerConfig()
	fullConfig.ParserOptions = pipeline.FullValueFlowOptions()
	full, _, _, _, _, _, _, _ := indexerRunWithConfig(t, root, fullConfig)
	require.Subset(t, resolvedSemanticSignatures(full), resolvedSemanticSignatures(base), "full value flow must preserve every fast resolved target")
	require.Empty(t, resolvedCandidateSignatures(full))
	semantic, _, _, _, _, _, _, _ := indexerRunWithConfig(t, root, newWebUICompatibleIndexerConfig())
	require.Subset(t, resolvedSemanticSignatures(semantic), resolvedSemanticSignatures(base), "Go Analysis must preserve every fast resolved target")
	require.Empty(t, resolvedCandidateSignatures(semantic))
}

func hasGoSecTruth(edges []*basetypes.Edge, truth goSecTargetTruth) bool {
	for _, edge := range edges {
		if edge == nil || edge.SourceFile != truth.file || edge.Line != truth.line || edge.Kind != truth.kind || basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.NodeKind == truth.target && target.PkgName == truth.pkg && target.TypeName == truth.typeName && target.Name == truth.name {
			return true
		}
	}
	return false
}

func unresolvedSignatures(edges []*basetypes.Edge) []string {
	return filteredGoEdgeSignatures(edges, func(edge *basetypes.Edge) bool { return edge != nil && basetypes.IsUnresolvedTarget(edge.To) })
}

func resolvedCandidateSignatures(edges []*basetypes.Edge) []string {
	return filteredGoEdgeSignatures(edges, func(edge *basetypes.Edge) bool {
		return edge != nil && !basetypes.IsUnresolvedTarget(edge.To) && basetypes.HasCandidateEvidence(edge)
	})
}

func resolvedSemanticSignatures(edges []*basetypes.Edge) []string {
	return filteredGoEdgeSignatures(edges, func(edge *basetypes.Edge) bool {
		return edge != nil && !basetypes.IsUnresolvedTarget(edge.To) && edge.Kind != basetypes.EdgeValueFlow
	})
}

func filteredGoEdgeSignatures(edges []*basetypes.Edge, keep func(*basetypes.Edge) bool) []string {
	result := make([]string, 0)
	for _, edge := range edges {
		if keep(edge) {
			result = append(result, fmt.Sprintf("%s:%d:%d:%s:%s->%s", edge.SourceFile, edge.Line, edge.SourceCol, edge.Kind, edge.From, edge.To))
		}
	}
	sort.Strings(result)
	return result
}
