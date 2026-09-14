package graph_sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

const openBenchmarkNodeCount = 5000
const openBenchmarkBindingCount = 1000

func BenchmarkOpenIntegrityModes(b *testing.B) {
	path := filepath.Join(b.TempDir(), "open.sqlite")
	store, err := Open(path)
	require.NoError(b, err)
	scopeID, err := scope.BuildScopeID("benchmark", "repo", ".")
	require.NoError(b, err)
	nodes := make([]*basetypes.Node, 0, openBenchmarkNodeCount)
	for i := range openBenchmarkNodeCount {
		node := &basetypes.Node{
			Kind: basetypes.KindFunction, Name: fmt.Sprintf("Function%d", i),
			FilePath: fmt.Sprintf("file%d.go", i), ScopeID: scopeID,
			WorkspaceID: "benchmark", RepoPrefix: "repo", ProjectID: ".",
		}
		node.InitNodeID()
		nodes = append(nodes, node)
	}
	edges := make([]*basetypes.Edge, 0, openBenchmarkNodeCount-1)
	for i := 1; i < len(nodes); i++ {
		edges = append(edges, &basetypes.Edge{
			From: nodes[i-1].ID, To: nodes[i].ID, Kind: basetypes.EdgeCalls,
			Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: nodes[i].ID, Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "benchmark candidate"}}}}},
		})
	}
	require.NoError(b, store.AddBatchContext(context.Background(), nodes, edges))
	bindings := make([]graph_store.ImportBinding, 0, openBenchmarkBindingCount)
	for i := range openBenchmarkBindingCount {
		bindings = append(bindings, graph_store.ImportBinding{
			WorkspaceID: "benchmark", ScopeID: scopeID, RepoPrefix: "repo", ProjectID: ".",
			FilePath: fmt.Sprintf("file%d.go", i), Language: basetypes.LanguageGo,
			ImportSiteID: basetypes.BuildImportSiteID(basetypes.ImportBindingSourceParserHeuristic, fmt.Sprintf("file%d.go", i), i+1, 1),
			ImportPath:   fmt.Sprintf("example/pkg%d", i), LocalName: fmt.Sprintf("pkg%d", i),
			BindingKind: basetypes.ImportBindingKindPackage, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
			CandidateUnitIDs: []string{"unit-a", "unit-b"}, ResolutionState: basetypes.ResolutionAmbiguous,
		})
	}
	require.NoError(b, store.UpsertImportBindingsInScopeContext(context.Background(), bindings))
	require.NoError(b, store.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
		ScopeID: scopeID, WorkspaceID: "benchmark", RepoPrefix: "repo", ProjectID: ".",
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
	}))
	require.NoError(b, store.Close())

	b.Run("normal", func(b *testing.B) {
		for range b.N {
			opened, openErr := OpenReadOnly(path)
			require.NoError(b, openErr)
			require.NoError(b, opened.Close())
		}
	})
	b.Run("validated", func(b *testing.B) {
		for range b.N {
			opened, openErr := OpenReadOnlyValidated(path)
			require.NoError(b, openErr)
			require.NoError(b, opened.Close())
		}
	})
}

func BenchmarkAddNodeContext(b *testing.B) {
	b.Run("unscoped", func(b *testing.B) {
		store, err := Open(":memory:")
		require.NoError(b, err)
		b.Cleanup(func() { require.NoError(b, store.Close()) })
		b.ResetTimer()
		for i := range b.N {
			err = store.AddNodeContext(context.Background(), &basetypes.Node{
				ID: fmt.Sprintf("node-%d", i), Kind: basetypes.KindFunction,
			})
			require.NoError(b, err)
		}
	})

	b.Run("scoped", func(b *testing.B) {
		store, err := Open(":memory:")
		require.NoError(b, err)
		b.Cleanup(func() { require.NoError(b, store.Close()) })
		scopeID, err := scope.BuildScopeID("benchmark", "repo", ".")
		require.NoError(b, err)
		b.ResetTimer()
		for i := range b.N {
			node := &basetypes.Node{
				Kind: basetypes.KindFunction, Name: fmt.Sprintf("Function%d", i),
				FilePath: fmt.Sprintf("file%d.go", i), ScopeID: scopeID,
				WorkspaceID: "benchmark", RepoPrefix: "repo", ProjectID: ".",
			}
			node.InitNodeID()
			err = store.AddNodeContext(context.Background(), node)
			require.NoError(b, err)
		}
	})
}
