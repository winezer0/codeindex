package chain

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func TestPathHydratorReturnsFunctionMetadataAndSourceSpans(t *testing.T) {
	root := t.TempDir()
	writeHydratorSource(t, root, "handler.go", "package app\n\nfunc Source() {\n\tSink()\n}\n\nfunc Sink() {}\n")
	graph := graph_memory.New()
	source := &basetypes.Node{
		ID: "source", Kind: basetypes.KindFunction, Name: "Source", QualName: "app.Source",
		PkgName: "app", FilePath: "handler.go", StartLine: 3, EndLine: 5,
		Language: basetypes.LanguageGo, RepoPrefix: "repo", ProjectID: "app",
	}
	sink := &basetypes.Node{
		ID: "sink", Kind: basetypes.KindFunction, Name: "Sink", QualName: "app.Sink",
		PkgName: "app", FilePath: "handler.go", StartLine: 7, EndLine: 7,
		Language: basetypes.LanguageGo, RepoPrefix: "repo", ProjectID: "app",
	}
	graph.AddNodeContext(context.Background(), source)
	graph.AddNodeContext(context.Background(), sink)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: source.ID, To: sink.ID, Kind: basetypes.EdgeCalls,
		SourceFile: "handler.go", Line: 4, Origin: basetypes.OriginASTResolved,
	})
	provider := hydratorSourceProvider{}
	chain, err := NewPathHydrator(graph, provider).HydratePath(context.Background(), Path{
		Nodes: []string{source.ID, sink.ID}, Edges: graph_testutil.OutEdges(t, context.Background(), graph, source.ID),
	})
	require.NoError(t, err)
	require.Equal(t, "app.Source", chain.Source.Node.QualName)
	require.Equal(t, basetypes.LanguageGo, chain.Source.Node.Language)
	require.True(t, chain.Source.Node.Resolved)
	require.NotNil(t, chain.Source.Node.Definition)
	require.Equal(t, "func Source() {\n\tSink()\n}", chain.Source.Node.Definition.Text)
	require.Len(t, chain.Hops, 1)
	require.Equal(t, basetypes.EdgeCalls, chain.Hops[0].Edge.Kind)
	require.NotNil(t, chain.Hops[0].CallSite)
	require.Equal(t, 4, chain.Hops[0].CallSite.Lines[0].Number)
	require.Equal(t, "\tSink()", chain.Hops[0].CallSite.Lines[0].Text)
	require.Equal(t, "app.Sink", chain.Sink.Node.QualName)
	require.Equal(t, "func Sink() {}", chain.Sink.Node.Definition.Text)
}
func TestRawResultCarriesNodesForReaderIndependentHydration(t *testing.T) {
	graph := graph_memory.New()
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source", QualName: "app.Source"}
	sink := &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink", QualName: "app.Sink"}
	graph.AddNodeContext(context.Background(), source)
	graph.AddNodeContext(context.Background(), sink)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: source.ID, To: sink.ID, Kind: basetypes.EdgeCalls})
	query := QueryResult{Paths: []Path{{Nodes: []string{source.ID, sink.ID}, Edges: graph_testutil.OutEdges(t, context.Background(), graph, source.ID)}}}
	raw, err := RawFromQueryResultContext(context.Background(), query, graph)
	require.NoError(t, err)
	chains, err := NewPathHydrator(nil, nil).HydrateResult(context.Background(), raw)
	require.NoError(t, err)
	require.Len(t, raw.Nodes, 2)
	require.Len(t, chains, 1)
	require.True(t, chains[0].Source.Node.Resolved)
	require.Equal(t, "app.Sink", chains[0].Sink.Node.QualName)
}

func TestRawFromQueryResultRejectsUnavailableReader(t *testing.T) {
	query := QueryResult{Paths: []Path{{Nodes: []string{"source"}}}}
	_, err := RawFromQueryResultContext(context.Background(), query, nil)
	require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
}
func TestPathHydratorRetainsSeedCandidateEvidence(t *testing.T) {
	graph := graph_memory.New()
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"}
	sink := &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink"}
	graph.AddNodeContext(context.Background(), source)
	graph.AddNodeContext(context.Background(), sink)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: source.ID, To: sink.ID, Kind: basetypes.EdgeCalls})
	result := SeedQueryResult{
		QueryResult: QueryResult{Paths: []Path{{Nodes: []string{source.ID, sink.ID}, Edges: graph_testutil.OutEdges(t, context.Background(), graph, source.ID), Confidence: 0.95}}},
		Sources:     []SeedCandidate{{Node: source, Score: 0.95, Reason: "typed receiver match", Evidence: []string{"import"}}},
		Targets:     []SeedCandidate{{Node: sink, Score: 1, Reason: "exact node id"}},
	}
	raw := RawVulnerabilityResult{
		QueryResult: result.QueryResult,
		Sources:     result.Sources,
		Targets:     result.Targets,
		Nodes:       result.Nodes,
	}
	chains, err := NewPathHydrator(graph, nil).HydrateResult(context.Background(), raw)
	require.NoError(t, err)
	require.Len(t, chains, 1)
	require.Equal(t, 0.95, chains[0].Source.Score)
	require.Equal(t, "typed receiver match", chains[0].Source.Reason)
	require.Equal(t, []string{"import"}, chains[0].Source.Evidence)
	require.Equal(t, "exact node id", chains[0].Sink.Reason)
	require.Equal(t, 0.95, chains[0].Confidence)
}
func TestPathHydratorPreservesCanonicalUnresolvedNode(t *testing.T) {
	graph := graph_memory.New()
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source"}
	graph.AddNodeContext(context.Background(), source)
	unresolved := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "QueryContext", Method: "QueryContext",
		TypeName: "DB", PkgName: "database/sql", Language: basetypes.LanguageGo,
	}
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: source.ID, To: unresolved.ToNodeID(), Kind: basetypes.EdgeCalls})
	chain, err := NewPathHydrator(graph, nil).HydratePath(context.Background(), Path{
		Nodes: []string{source.ID, unresolved.ToNodeID()}, Edges: graph_testutil.OutEdges(t, context.Background(), graph, source.ID),
	})
	require.NoError(t, err)
	require.Len(t, chain.Hops, 1)
	require.False(t, chain.Sink.Node.Resolved)
	require.Equal(t, basetypes.KindMethod, chain.Sink.Node.Kind)
	require.Equal(t, "DB", chain.Sink.Node.TypeName)
	require.Equal(t, "QueryContext", chain.Sink.Node.Method)
	require.Equal(t, "database/sql", chain.Sink.Node.PkgName)
}
func TestPathHydratorSupportsMetadataOnlyModeAndCancellation(t *testing.T) {
	graph := graph_memory.New()
	node := &basetypes.Node{ID: "node", Kind: basetypes.KindFunction, Name: "Node", FilePath: "missing.go", StartLine: 1}
	graph.AddNodeContext(context.Background(), node)
	hydrator := NewPathHydrator(graph, nil, HydrateOptions{})
	chain, err := hydrator.HydratePath(context.Background(), Path{Nodes: []string{node.ID}})
	require.NoError(t, err)
	require.Nil(t, chain.Source.Node.Definition)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = hydrator.HydratePath(ctx, Path{Nodes: []string{node.ID}})
	require.ErrorIs(t, err, context.Canceled)
	provider := hydratorSourceProvider{}
	chain, err = NewPathHydrator(graph, provider).HydratePath(context.Background(), Path{Nodes: []string{node.ID}})
	require.NoError(t, err)
	require.NotNil(t, chain.Source.Node.Definition)
	require.False(t, chain.Source.Node.Definition.Available)
	require.NotEmpty(t, chain.Source.Node.Definition.Error)
}

type hydratorSourceProvider struct{}

func (hydratorSourceProvider) ReadSpan(_ context.Context, _ SourceFile, span SourceSpan) (SourceSnippet, error) {
	if span.StartLine == 3 {
		return SourceSnippet{Span: span, Available: true, Lines: []SourceLine{{Number: 3, Text: "func Source() {"}, {Number: 4, Text: "\tSink()"}, {Number: 5, Text: "}"}}, Text: "func Source() {\n\tSink()\n}"}, nil
	}
	if span.StartLine == 4 {
		return SourceSnippet{Span: span, Available: true, Lines: []SourceLine{{Number: 4, Text: "\tSink()"}}, Text: "\tSink()"}, nil
	}
	if span.StartLine == 7 {
		return SourceSnippet{Span: span, Available: true, Lines: []SourceLine{{Number: 7, Text: "func Sink() {}"}}, Text: "func Sink() {}"}, nil
	}
	return SourceSnippet{Span: span, Available: false, Error: "source unavailable"}, nil
}
func writeHydratorSource(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
