package graphquery

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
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
	provider, err := NewFileSourceProvider(root)
	require.NoError(t, err)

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

func TestRawVulnerabilityResultPreservesQueryDiagnostics(t *testing.T) {
	query := QueryResult{Paths: []Path{{Nodes: []string{"source", "sink"}}}, Reachable: []string{"sink"}, Visited: 2, Truncated: true}
	raw := query.Raw()
	fromFunction := RawFromQueryResult(query)

	require.Equal(t, query.Paths, raw.Paths)
	require.Equal(t, query.Reachable, raw.Reachable)
	require.Equal(t, query.Visited, raw.Visited)
	require.True(t, raw.Truncated)
	require.Equal(t, query.Paths, fromFunction.Paths)
}

func TestRawResultCarriesNodesForReaderIndependentHydration(t *testing.T) {
	graph := graph_memory.New()
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Name: "Source", QualName: "app.Source"}
	sink := &basetypes.Node{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink", QualName: "app.Sink"}
	graph.AddNodeContext(context.Background(), source)
	graph.AddNodeContext(context.Background(), sink)
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: source.ID, To: sink.ID, Kind: basetypes.EdgeCalls})
	query := QueryResult{Paths: []Path{{Nodes: []string{source.ID, sink.ID}, Edges: graph_testutil.OutEdges(t, context.Background(), graph, source.ID)}}}

	raw, err := query.RawContext(context.Background(), graph)
	require.NoError(t, err)
	chains, err := NewPathHydrator(nil, nil).HydrateResult(context.Background(), raw)

	require.NoError(t, err)
	require.Len(t, raw.Nodes, 2)
	require.Len(t, chains, 1)
	require.True(t, chains[0].Source.Node.Resolved)
	require.Equal(t, "app.Sink", chains[0].Sink.Node.QualName)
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

	chains, err := NewPathHydrator(graph, nil).HydrateSeedResult(context.Background(), result)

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

	provider, err := NewFileSourceProvider(t.TempDir())
	require.NoError(t, err)
	chain, err = NewPathHydrator(graph, provider).HydratePath(context.Background(), Path{Nodes: []string{node.ID}})
	require.NoError(t, err)
	require.NotNil(t, chain.Source.Node.Definition)
	require.False(t, chain.Source.Node.Definition.Available)
	require.NotEmpty(t, chain.Source.Node.Definition.Error)
}

func writeHydratorSource(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}
