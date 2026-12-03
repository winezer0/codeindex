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
	for _, edge := range edges {
		if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
			continue
		}
		unexpectedUnresolved = append(unexpectedUnresolved, fmt.Sprintf("%s:%d:%d:%s:%s", edge.SourceFile, edge.Line, edge.SourceCol, edge.Kind, edge.To))
	}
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
		{file: "pkg/handler/unsafe/untar.go", line: 46, kind: basetypes.EdgeReads, target: basetypes.KindVariable, pkg: "io", name: "EOF"},
		{file: "pkg/handler/unsafe/untar.go", line: 55, kind: basetypes.EdgeReads, target: basetypes.KindConstant, pkg: "archive/tar", name: "TypeDir"},
		{file: "pkg/handler/unsafe/untar.go", line: 55, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "archive/tar", typeName: "Header", name: "Typeflag"},
		{file: "pkg/handler/unsafe/untar.go", line: 87, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "mime/multipart", typeName: "FileHeader", name: "Filename"},
		{file: "main.go", line: 30, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "core", typeName: "Server", name: "Server"},
		{file: "pkg/handler/safe/proxy.go", line: 15, kind: basetypes.EdgeCalls, target: basetypes.KindFunction, pkg: "errors", name: "New"},
		{file: "pkg/handler/safe/proxy.go", line: 16, kind: basetypes.EdgeCalls, target: basetypes.KindFunction, pkg: "errors", name: "New"},
		{file: "pkg/handler/research/read_body.go", line: 22, kind: basetypes.EdgeReads, target: basetypes.KindConstant, pkg: "os", name: "O_RDWR"},
		{file: "pkg/handler/research/read_body.go", line: 22, kind: basetypes.EdgeReads, target: basetypes.KindConstant, pkg: "os", name: "O_CREATE"},
		{file: "pkg/handler/safe/upload_file.go", line: 25, kind: basetypes.EdgeReads, target: basetypes.KindField, pkg: "mime/multipart", typeName: "FileHeader", name: "Filename"},
		{file: "pkg/handler/safe/proxy.go", line: 47, kind: basetypes.EdgeReads, target: basetypes.KindVariable, pkg: "net/http", name: "DefaultTransport"},
	}
	for _, truth := range truths {
		truth := truth
		t.Run(fmt.Sprintf("%s:%d:%s:%s", truth.file, truth.line, truth.kind, truth.name), func(t *testing.T) {
			require.True(t, hasGoSecTruth(edges, truth), "missing exact target %#v", truth)
		})
	}
}

// TestIndexer_GoResolutionModeMonotonicity verifies optional flow and compiler refinements preserve fast targets.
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
	require.Subset(t, resolvedCompilerSignatures(semantic), resolvedSemanticSignatures(base), "Go Analysis must preserve every fast resolved target and source occurrence")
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

// resolvedCompilerSignatures admits only compiler-proven lexical refinements at the exact original target and position.
func resolvedCompilerSignatures(edges []*basetypes.Edge) []string {
	result := resolvedSemanticSignatures(edges)
	for _, edge := range edges {
		if !compilerProvenLexicalReference(edge) {
			continue
		}
		read := *edge
		read.Kind = basetypes.EdgeReads
		result = append(result, filteredGoEdgeSignatures([]*basetypes.Edge{&read}, func(*basetypes.Edge) bool { return true })...)
	}
	sort.Strings(result)
	return result
}

// compilerProvenLexicalReference excludes storage accesses and speculative or unconfirmed references.
func compilerProvenLexicalReference(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeReferences || edge.Origin != basetypes.OriginLSPResolved || edge.Meta[basetypes.MetaSemanticSource] != "go-typecheck" || basetypes.IsUnresolvedTarget(edge.To) || edge.Meta[basetypes.MetaCandidate] == true || basetypes.HasCandidateEvidence(edge) {
		return false
	}
	kind := basetypes.ToNodeFromID(edge.To).NodeKind
	return kind == basetypes.KindLocal || kind == basetypes.KindParam
}

// TestCompilerReferenceRefinement requires exact occurrence identity and never relaxes field or global reads.
func TestCompilerReferenceRefinement(t *testing.T) {
	tests := []struct {
		name, origin, provider string
		kind                   basetypes.NodeKind
		line, col              int
		candidate, want        bool
	}{
		{"local", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindLocal, 2, 4, false, true},
		{"parameter", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindParam, 2, 4, false, true},
		{"field", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindField, 2, 4, false, false},
		{"global", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindVariable, 2, 4, false, false},
		{"unconfirmed", basetypes.OriginASTResolved, "go-typecheck", basetypes.KindLocal, 2, 4, false, false},
		{"other provider", basetypes.OriginLSPResolved, "other", basetypes.KindLocal, 2, 4, false, false},
		{"candidate", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindLocal, 2, 4, true, false},
		{"other line", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindLocal, 3, 4, false, false},
		{"other column", basetypes.OriginLSPResolved, "go-typecheck", basetypes.KindLocal, 2, 5, false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target := basetypes.ToNode{NodeKind: test.kind, Name: "value", FilePath: "unit.go", StartLine: 1, StartCol: 1, Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
			read := &basetypes.Edge{From: "owner", To: target, Kind: basetypes.EdgeReads, SourceFile: "unit.go", Line: 2, SourceCol: 4}
			proof := *read
			proof.Kind, proof.Origin, proof.Line, proof.SourceCol = basetypes.EdgeReferences, test.origin, test.line, test.col
			proof.Meta = map[string]any{basetypes.MetaSemanticSource: test.provider, basetypes.MetaCandidate: test.candidate}
			got := resolvedCompilerSignatures([]*basetypes.Edge{&proof})
			key := resolvedSemanticSignatures([]*basetypes.Edge{read})[0]
			if test.want {
				require.Contains(t, got, key)
			} else {
				require.NotContains(t, got, key)
			}
			require.Contains(t, got, resolvedSemanticSignatures([]*basetypes.Edge{&proof})[0])
		})
	}
	require.Empty(t, resolvedCompilerSignatures([]*basetypes.Edge{nil}))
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
