package graph_sqlite_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func openRefFactStore(t *testing.T) *graph_sqlite.Store {
	t.Helper()
	s, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "rf.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestRefFacts_Roundtrip(t *testing.T) {
	s := openRefFactStore(t)
	facts := []graph_store.RefFact{
		{RepoPrefix: "", FromID: "a.go::A", ToID: "b.go::B", Kind: string(basetypes.EdgeCalls), RefName: "B", Line: 7, Origin: basetypes.OriginASTResolved, FilePath: "a.go", Lang: "go", Candidates: []string{"b.go::B", "c.go::B"}},
		{RepoPrefix: "", FromID: "a.go::A", ToID: "d.go::D", Kind: string(basetypes.EdgeReferences), RefName: "D", Line: 9, Origin: basetypes.OriginLSPResolved, FilePath: "a.go", Lang: "go"},
	}
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", facts))

	got, err := s.LoadRefFactsByFilesContext(context.Background(), "", []string{"a.go"})
	require.NoError(t, err)
	require.Len(t, got, 2)

	byTo := map[string]graph_store.RefFact{}
	for _, f := range got {
		byTo[f.ToID] = f
	}
	require.Equal(t, basetypes.OriginASTResolved, byTo["b.go::B"].Origin)
	require.Equal(t, []string{"b.go::B", "c.go::B"}, byTo["b.go::B"].Candidates)
	require.Equal(t, 7, byTo["b.go::B"].Line)
	require.Equal(t, basetypes.OriginLSPResolved, byTo["d.go::D"].Origin)

	// LoadRefFactsByFiles with empty file list returns all for the repo.
	all, err := s.LoadRefFactsByFilesContext(context.Background(), "", nil)
	require.NoError(t, err)
	require.Len(t, all, 2)
}

func TestRefFacts_DeleteByFile(t *testing.T) {
	s := openRefFactStore(t)
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", []graph_store.RefFact{
		{FromID: "a.go::A", ToID: "x", Kind: string(basetypes.EdgeCalls), FilePath: "a.go"},
		{FromID: "b.go::B", ToID: "y", Kind: string(basetypes.EdgeCalls), FilePath: "b.go"},
	}))
	require.NoError(t, s.DeleteRefFactsByFilesContext(context.Background(), "", []string{"a.go"}))
	got, err := s.LoadRefFactsByFilesContext(context.Background(), "", nil)
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "b.go", got[0].FilePath)
}

func TestRefFacts_RepoScoping(t *testing.T) {
	s := openRefFactStore(t)
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "repoA", []graph_store.RefFact{{FromID: "f::A", ToID: "tA", Kind: string(basetypes.EdgeCalls), FilePath: "f.go"}}))
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "repoB", []graph_store.RefFact{{FromID: "f::A", ToID: "tB", Kind: string(basetypes.EdgeCalls), FilePath: "f.go"}}))

	a, err := s.LoadRefFactsByFilesContext(context.Background(), "repoA", []string{"f.go"})
	require.NoError(t, err)
	require.Len(t, a, 1)
	require.Equal(t, "tA", a[0].ToID)

	// Deleting repoA's file must not touch repoB.
	require.NoError(t, s.DeleteRefFactsByFilesContext(context.Background(), "repoA", []string{"f.go"}))
	b, err := s.LoadRefFactsByFilesContext(context.Background(), "repoB", []string{"f.go"})
	require.NoError(t, err)
	require.Len(t, b, 1)
	require.Equal(t, "tB", b[0].ToID)
}

func TestRefFacts_Chunking(t *testing.T) {
	s := openRefFactStore(t)
	const n = 500 // > refFactChunk (80)
	facts := make([]graph_store.RefFact, n)
	for i := range facts {
		facts[i] = graph_store.RefFact{FromID: fmt.Sprintf("a.go::f%d", i), ToID: fmt.Sprintf("t%d", i), Kind: string(basetypes.EdgeCalls), FilePath: "a.go"}
	}
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", facts))
	got, err := s.LoadRefFactsByFilesContext(context.Background(), "", []string{"a.go"})
	require.NoError(t, err)
	require.Len(t, got, n)
}

func TestRefFacts_EmptyNoop(t *testing.T) {
	s := openRefFactStore(t)
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", nil))
	require.NoError(t, s.DeleteRefFactsByFilesContext(context.Background(), "", nil))
	got, err := s.LoadRefFactsByFilesContext(context.Background(), "", nil)
	require.NoError(t, err)
	require.Empty(t, got)
}

func TestRefFacts_LoadByTargets(t *testing.T) {
	s := openRefFactStore(t)
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", []graph_store.RefFact{
		{FromID: "b.go::Caller", ToID: "a.go::F", Kind: string(basetypes.EdgeCalls), RefName: "F", Line: 3, Origin: basetypes.OriginASTResolved, FilePath: "b.go", Lang: "go"},
		{FromID: "c.go::Other", ToID: "a.go::F", Kind: string(basetypes.EdgeReferences), RefName: "F", FilePath: "c.go"},
		{FromID: "c.go::Other", ToID: "a.go::G", Kind: string(basetypes.EdgeCalls), RefName: "G", FilePath: "c.go"},
		{FromID: "d.go::X", ToID: "z.go::Z", Kind: string(basetypes.EdgeCalls), RefName: "Z", FilePath: "d.go"},
	}))

	byFile, err := s.LoadRefFactsByTargetsContext(context.Background(), "", []string{"a.go::F", "a.go::G"})
	require.NoError(t, err)
	require.Len(t, byFile, 2, "facts must be grouped by source file: %v", byFile)
	require.Len(t, byFile["b.go"], 1)
	require.Equal(t, "a.go::F", byFile["b.go"][0].ToID)
	require.Equal(t, "F", byFile["b.go"][0].RefName)
	require.Equal(t, basetypes.OriginASTResolved, byFile["b.go"][0].Origin)
	require.Len(t, byFile["c.go"], 2, "both of c.go's facts target the queried symbols")
	require.NotContains(t, byFile, "d.go", "a fact targeting an unqueried symbol must not match")
}

func TestRefFacts_LoadByTargets_EmptyAndMissing(t *testing.T) {
	s := openRefFactStore(t)
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", []graph_store.RefFact{
		{FromID: "a.go::A", ToID: "b.go::B", Kind: string(basetypes.EdgeCalls), FilePath: "a.go"},
	}))

	// Empty input: empty, non-nil map.
	empty, err := s.LoadRefFactsByTargetsContext(context.Background(), "", nil)
	require.NoError(t, err)
	require.NotNil(t, empty)
	require.Empty(t, empty)

	// A target nothing references: no rows, no error.
	miss, err := s.LoadRefFactsByTargetsContext(context.Background(), "", []string{"nope::Missing"})
	require.NoError(t, err)
	require.Empty(t, miss)
}

func TestRefFacts_LoadByTargets_RepoScoping(t *testing.T) {
	s := openRefFactStore(t)
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "repoA", []graph_store.RefFact{{FromID: "fa::A", ToID: "shared::T", Kind: string(basetypes.EdgeCalls), FilePath: "fa.go"}}))
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "repoB", []graph_store.RefFact{{FromID: "fb::B", ToID: "shared::T", Kind: string(basetypes.EdgeCalls), FilePath: "fb.go"}}))

	a, err := s.LoadRefFactsByTargetsContext(context.Background(), "repoA", []string{"shared::T"})
	require.NoError(t, err)
	require.Len(t, a, 1)
	require.Len(t, a["fa.go"], 1)
	require.Equal(t, "repoA", a["fa.go"][0].RepoPrefix, "loaded facts must carry the queried repo prefix")
	require.NotContains(t, a, "fb.go", "another repo's facts must not leak into the result")
}

func TestRefFacts_LoadByTargets_Chunking(t *testing.T) {
	s := openRefFactStore(t)
	const n = 500 // > refFactChunk (80)
	facts := make([]graph_store.RefFact, n)
	targets := make([]string, n)
	for i := range facts {
		facts[i] = graph_store.RefFact{
			FromID:   fmt.Sprintf("src%d.go::f", i),
			ToID:     fmt.Sprintf("dst.go::t%d", i),
			Kind:     string(basetypes.EdgeCalls),
			FilePath: fmt.Sprintf("src%d.go", i),
		}
		targets[i] = fmt.Sprintf("dst.go::t%d", i)
	}
	require.NoError(t, s.BulkSetRefFactsContext(context.Background(), "", facts))

	byFile, err := s.LoadRefFactsByTargetsContext(context.Background(), "", targets)
	require.NoError(t, err)
	require.Len(t, byFile, n, "every chunked target must come back grouped under its source file")
}
