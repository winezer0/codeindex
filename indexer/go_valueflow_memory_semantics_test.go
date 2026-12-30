package indexer_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/pipeline"
	"github.com/winezer0/parser/tsmgr"
)

// TestGoValueFlowMemorySemanticsPersistAcrossBackends checks exact source facts after SQLite reopen.
func TestGoValueFlowMemorySemanticsPersistAcrossBackends(t *testing.T) {
	fixture := NewRepoFixture().SetGoMod("example.com/valueflow").AddFile("main.go", `package sample
type Nested struct{ F, G string }
type Box struct{ N Nested }
func sink(string) {}
func overwrite(input string, flag bool) {
 var x Box
 x.N.F = input
 x.N.G = input
 x.N = Nested{}
 sink(x.N.F)
 sink(x.N.G)
 x.N.F = input
 if flag { x.N = Nested{} }
 sink(x.N.F)
}
type PointerBox struct{ P *Nested; V Nested }
func copy(input, replacement string) {
 p := &Nested{}
 p.F = input
 x := PointerBox{P: p}
 x.V.F = input
 y := x
 y.P.F = replacement
 y.V.F = replacement
 sink(x.P.F)
 sink(x.V.F)
 old := x.P
 q := &Nested{}
 q.F = input
 x.P = q
 sink(old.F)
 sink(x.P.F)
}
type RangeItem struct{ F string }
func rangePointers(first, second string) {
 values := []*RangeItem{
  &RangeItem{F: first},
  &RangeItem{F: second},
 }
 for _, item := range values {
  sink(item.F)
 }
}
type ReturnItem struct{ F string }
func makeValue(input string) ReturnItem { return ReturnItem{F: input} }
func runReturned(input string) {
 value := makeValue(input)
 sink(value.F)
}
func identity(input string) string { return input }
var packageSeed = "seed"
var packageOutput = func(value string) string { return identity(value) }(packageSeed)
func replacedParameter(input string) ReturnItem {
 input = "safe"
 return ReturnItem{F:input}
}
func runReplaced(input string) {
 value := replacedParameter(input)
 sink(value.F)
}
func runCallback(input string, makeValue func(string) ReturnItem) {
 value := makeValue(input)
 sink(value.F)
}
func runIndependent(first, second, third string) {
 a := &RangeItem{F:first}
 b := &RangeItem{F:second}
 values := []*RangeItem{a,b}
 for _, item := range values { sink(item.F) }
 sink(a.F)
 for _, item := range values { item.F = third }
 sink(a.F)
 a.F = third
 sink(a.F)
}
`).AddFile("catalog_globals.go", `package sample
import (
 "errors"
 streams "io"
 transport "net/http"
 clock "time"
)
func consumeCatalogValue(any) {}
func catalogGlobals(err error) {
 _ = errors.Is(err, streams.EOF)
 _ = clock.Date(2026, 1, 1, 0, 0, 0, 0, clock.UTC)
 consumeCatalogValue(transport.DefaultTransport)
}
`)
	root := fixture.Write(t)
	options := pipeline.FullValueFlowOptions()
	config := DefaultConfig()
	config.ParserOptions = options
	config.MaxWorkers = 1

	var baselineNodes []*basetypes.Node
	var baselineEdges []*basetypes.Edge
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.ContextGraphWriter
			var sqliteStore *graph_sqlite.Store
			var sqlitePath string
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				sqlitePath = filepath.Join(t.TempDir(), "valueflow.sqlite")
				var err error
				sqliteStore, err = graph_sqlite.Open(sqlitePath)
				require.NoError(t, err)
				store = sqliteStore
			}
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, config, nil)
			require.NoError(t, err)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			require.NoError(t, idx.Close())

			var nodes []*basetypes.Node
			var edges []*basetypes.Edge
			if backend == "sqlite" {
				require.NoError(t, sqliteStore.Close())
				reader, err := graph_sqlite.OpenReadOnly(sqlitePath)
				require.NoError(t, err)
				nodes = graph_testutil.AllNodes(t, t.Context(), reader)
				edges = graph_testutil.AllEdges(t, t.Context(), reader)
				require.NoError(t, reader.Close())
			} else {
				nodes = graph_testutil.AllNodes(t, t.Context(), store)
				edges = graph_testutil.AllEdges(t, t.Context(), store)
			}

			assertGoMemorySemantics(t, nodes, edges, indexed.Quality.DiagnosticSamples)
			assertGoReviewedMemorySemantics(t, nodes, edges)
			assertGoCatalogGlobalIdentities(t, nodes)
			if baselineNodes == nil {
				baselineNodes, baselineEdges = nodes, edges
				return
			}
			require.Equal(t, canonicalGraphSignatures(t, baselineNodes), canonicalGraphSignatures(t, nodes), "serialized node facts must match")
			require.Equal(t, canonicalGraphSignatures(t, baselineEdges), canonicalGraphSignatures(t, edges), "serialized edge facts must match")
		})
	}
}

// assertGoCatalogGlobalIdentities verifies imported aliases retain canonical external identities after persistence.
func assertGoCatalogGlobalIdentities(t *testing.T, nodes []*basetypes.Node) {
	t.Helper()
	for _, test := range []struct{ pkg, name, qualified string }{
		{"io", "EOF", "io.EOF"},
		{"time", "UTC", "time.UTC"},
		{"net/http", "DefaultTransport", "net/http.DefaultTransport"},
	} {
		var found *basetypes.Node
		for _, node := range nodes {
			if node.Kind == basetypes.KindVariable && node.Name == test.name && node.PkgName == test.pkg && node.ResolutionState == basetypes.ResolutionExternal {
				found = node
				break
			}
		}
		require.NotNil(t, found, "catalog global %s was not persisted", test.qualified)
		require.Equal(t, test.qualified, found.QualName)
		require.Empty(t, found.FilePath)
		require.Equal(t, test.qualified, basetypes.ToNodeFromID(found.ID).QualName)
	}
}

// assertGoReviewedMemorySemantics checks the actual persisted facts, including SQLite read-only reopen.
func assertGoReviewedMemorySemantics(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	for _, test := range []struct {
		line int
		want []goPersistedValueSource
	}{
		{line: 59, want: []goPersistedValueSource{{line: 58, candidate: true}}},
		{line: 63, want: []goPersistedValueSource{{line: 62, candidate: true}}},
		{line: 69, want: []goPersistedValueSource{{line: 66, candidate: true}, {line: 67, candidate: true}}},
		{line: 70, want: []goPersistedValueSource{{line: 66}}},
		{line: 72, want: []goPersistedValueSource{{line: 66, candidate: true}, {line: 71, candidate: true}}},
		{line: 74, want: []goPersistedValueSource{{line: 73}}},
	} {
		require.Equal(t, test.want, persistedGoReadSources(nodes, edges, test.line), "reviewed read at line %d", test.line)
	}
	// Default indexing retains an opaque field fallback. It must never be
	// mistaken for the direct parameter proof rejected by the parser.
	for _, node := range nodes {
		if node.Name != "$access_value" || node.StartLine != 59 && node.StartLine != 63 {
			continue
		}
		for _, edge := range edges {
			if edge.To == node.ID && edge.Kind == basetypes.EdgeValueFlow {
				require.Equal(t, basetypes.ValueAssumptionOpaqueField, edge.Meta[basetypes.MetaValueAssumption])
				require.Equal(t, true, edge.Meta[basetypes.MetaCandidate])
			}
		}
	}
}

// TestGoInlinePointerLiteralPersistsAcrossBackends checks allocations and forwarded fields after SQLite reopen.
func TestGoInlinePointerLiteralPersistsAcrossBackends(t *testing.T) {
	fixture := NewRepoFixture().SetGoMod("example.com/valueflow").AddFile("main.go", `package sample
type Nested struct{ F string }
type Box struct{ P *Nested }
func sink(string) {}
func run(first, second string) {
 x := Box{P: &Nested{F: first}}
 sink(x.P.F)
 old := x.P
 x.P = &Nested{F: second}
 sink(x.P.F)
 sink(old.F)
}
func makeNested(input string) Nested { return Nested{F:input} }
func forwardNested(input string) Nested { return makeNested(input) }
func returnedFields(
 first string,
 second string,
) {
 left := forwardNested(first); right := forwardNested(second)
 sink(left.F)
 sink(right.F)
}`)
	root := fixture.Write(t)
	options := pipeline.FullValueFlowOptions()
	config := DefaultConfig()
	config.ParserOptions = options
	var baselineNodes []*basetypes.Node
	var baselineEdges []*basetypes.Edge
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.ContextGraphWriter
			var sqliteStore *graph_sqlite.Store
			var sqlitePath string
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				sqlitePath = filepath.Join(t.TempDir(), "inline-pointer.sqlite")
				var err error
				sqliteStore, err = graph_sqlite.Open(sqlitePath)
				require.NoError(t, err)
				store = sqliteStore
			}
			registry := tsmgr.NewRegistry()
			registry.RegisterAllWithOptions(options)
			idx, err := indexer.New(store, registry, config, nil)
			require.NoError(t, err)
			indexed, err := idx.IndexCtx(t.Context(), root)
			require.NoError(t, err)
			require.Empty(t, indexed.FailedFiles)
			require.NoError(t, idx.Close())

			var nodes []*basetypes.Node
			var edges []*basetypes.Edge
			if backend == "sqlite" {
				require.NoError(t, sqliteStore.Close())
				reader, err := graph_sqlite.OpenReadOnly(sqlitePath)
				require.NoError(t, err)
				nodes = graph_testutil.AllNodes(t, t.Context(), reader)
				edges = graph_testutil.AllEdges(t, t.Context(), reader)
				require.NoError(t, reader.Close())
			} else {
				nodes = graph_testutil.AllNodes(t, t.Context(), store)
				edges = graph_testutil.AllEdges(t, t.Context(), store)
			}
			for _, test := range []struct {
				line int
				want goPersistedValueSource
			}{{line: 7, want: goPersistedValueSource{line: 6}}, {line: 10, want: goPersistedValueSource{line: 9}}, {line: 11, want: goPersistedValueSource{line: 6}}} {
				require.Contains(t, persistedGoReadSources(nodes, edges, test.line), test.want, "read at line %d", test.line)
			}
			for _, test := range []struct{ read, source int }{{20, 16}, {21, 17}} {
				require.Contains(t, persistedGoReadSources(nodes, edges, test.read), goPersistedValueSource{line: test.source, candidate: true})
			}
			if baselineNodes == nil {
				baselineNodes, baselineEdges = nodes, edges
				return
			}
			require.Equal(t, canonicalGraphSignatures(t, baselineNodes), canonicalGraphSignatures(t, nodes))
			require.Equal(t, canonicalGraphSignatures(t, baselineEdges), canonicalGraphSignatures(t, edges))
		})
	}
}

// canonicalGraphSignatures compares semantic JSON facts independently of in-memory Go map value types.
func canonicalGraphSignatures[T any](t *testing.T, values []T) []string {
	t.Helper()
	signatures := make([]string, 0, len(values))
	for _, value := range values {
		encoded, err := json.Marshal(value)
		require.NoError(t, err)
		var normalized any
		require.NoError(t, json.Unmarshal(encoded, &normalized))
		encoded, err = json.Marshal(normalized)
		require.NoError(t, err)
		hash := sha256.Sum256(encoded)
		signatures = append(signatures, fmt.Sprintf("%T:%s", value, hex.EncodeToString(hash[:])))
	}
	sort.Strings(signatures)
	return signatures
}

// assertGoMemorySemantics checks strong and weak subtree updates plus shallow pointer copies.
func assertGoMemorySemantics(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge, diagnosticSamples []indexer.QualityDiagnosticSample) {
	t.Helper()
	var packageSeed, packageOutput, packageClosure, packageParameter *basetypes.Node
	for _, node := range nodes {
		if node.Kind == basetypes.KindVariable && node.Name == "packageSeed" {
			packageSeed = node
		}
		if node.Kind == basetypes.KindVariable && node.Name == "packageOutput" {
			packageOutput = node
		}
		if node.Kind == basetypes.KindClosure {
			packageClosure = node
		}
		if node.Kind == basetypes.KindParam && node.Name == "value" {
			packageParameter = node
		}
	}
	require.NotNil(t, packageSeed)
	require.NotNil(t, packageOutput)
	require.NotNil(t, packageClosure)
	require.NotNil(t, packageParameter)
	var packageArgument, packageResult, packageParameterOwner bool
	for _, edge := range edges {
		packageArgument = packageArgument || edge.Kind == basetypes.EdgeArgOf && edge.From == packageSeed.ID && edge.To == packageParameter.ID
		packageResult = packageResult || edge.Kind == basetypes.EdgeReturnsTo && edge.From == packageClosure.ID && edge.To == packageOutput.ID
		packageParameterOwner = packageParameterOwner || edge.Kind == basetypes.EdgeParamOf && edge.From == packageParameter.ID && edge.To == packageClosure.ID
	}
	require.True(t, packageArgument, "package initializer argument should reach the canonical closure parameter")
	require.True(t, packageResult, "package initializer result should survive persistence")
	require.True(t, packageParameterOwner, "argument target should belong to the invoked closure")
	missing := map[int]bool{}
	for _, sample := range diagnosticSamples {
		if sample.Detail.Code == basetypes.GapValueDefinitionMissing {
			missing[sample.Detail.Line] = true
		}
	}
	var compactMissingCode bool
	for _, node := range nodes {
		compactMissingCode = compactMissingCode || slices.Contains(basetypes.ValueFlowGapCodes(node), basetypes.GapValueDefinitionMissing)
		require.Empty(t, node.Meta[basetypes.MetaValueFlowDiagnostics], "completed index must not persist verbose node diagnostics")
	}
	require.True(t, compactMissingCode, "compact gap code must survive verbose diagnostic compaction")
	require.True(t, missing[10], "strong parent replacement must retain the missing child-field diagnostic")
	require.True(t, missing[11], "strong parent replacement must retain the sibling child-field diagnostic")
	for _, test := range []struct {
		line          int
		forbiddenLine int
		wantSource    goPersistedValueSource
		want          bool
	}{
		{line: 10, forbiddenLine: 7},
		{line: 11, forbiddenLine: 8},
		{line: 14, wantSource: goPersistedValueSource{line: 12, candidate: true}, want: true},
		{line: 25, wantSource: goPersistedValueSource{line: 23}, want: true},
		{line: 26, wantSource: goPersistedValueSource{line: 21}, want: true},
		{line: 31, wantSource: goPersistedValueSource{line: 23}, want: true},
		{line: 32, wantSource: goPersistedValueSource{line: 29}, want: true},
		{line: 41, wantSource: goPersistedValueSource{line: 37, candidate: true}, want: true},
		{line: 41, wantSource: goPersistedValueSource{line: 38, candidate: true}, want: true},
		{line: 48, wantSource: goPersistedValueSource{line: 46, candidate: true}, want: true},
	} {
		sources := persistedGoReadSources(nodes, edges, test.line)
		if test.forbiddenLine > 0 {
			for _, source := range sources {
				require.NotEqual(t, test.forbiddenLine, source.line, "read at line %d retained replaced input: %+v", test.line, sources)
			}
		}
		if test.want {
			require.Contains(t, sources, test.wantSource, "read at line %d: %+v", test.line, sources)
		}
	}
}

type goPersistedValueSource struct {
	line      int
	candidate bool
}

// persistedGoReadSources returns exact write-operation locations reaching one field read.
func persistedGoReadSources(nodes []*basetypes.Node, edges []*basetypes.Edge, line int) []goPersistedValueSource {
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		nodesByID[node.ID] = node
	}
	var sources []goPersistedValueSource
	for _, node := range nodes {
		if node.Name != "$access_value" || node.StartLine != line || node.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessRead {
			continue
		}
		for _, edge := range edges {
			if edge.Kind != basetypes.EdgeValueFlow || edge.To != node.ID {
				continue
			}
			if source := nodesByID[edge.From]; source != nil {
				sources = append(sources, goPersistedValueSource{line: source.StartLine, candidate: edge.Meta[basetypes.MetaCandidate] == true})
			}
		}
	}
	sort.Slice(sources, func(i, j int) bool {
		if sources[i].line != sources[j].line {
			return sources[i].line < sources[j].line
		}
		return !sources[i].candidate && sources[j].candidate
	})
	return sources
}
