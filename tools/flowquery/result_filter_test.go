package flowquery

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type resultFilterStore interface {
	graph_store.ContextReader
	AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
}

// TestFlowQueryPreservesPersistedBindingAlternatives checks storage, native view, and DTO projection.
func TestFlowQueryPreservesPersistedBindingAlternatives(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			scopeID, err := scope.BuildScopeID("workspace-filter", "repo-filter", ".")
			require.NoError(t, err)
			var store resultFilterStore = graph_memory.New()
			var databasePath string
			if backend == "sqlite" {
				databasePath = filepath.Join(t.TempDir(), "columns.sqlite")
				db, err := graph_sqlite.Open(databasePath)
				require.NoError(t, err)
				require.NoError(t, db.SetRepoIndexStateContext(context.Background(), graph_store.RepoIndexState{
					ScopeID: scopeID, WorkspaceID: "workspace-filter", RepoPrefix: "repo-filter", ProjectID: ".",
					AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
				}))
				store = db
			}
			ctx := context.Background()
			nodes := []*basetypes.Node{
				{Name: "a", Kind: basetypes.KindFunction}, {Name: "b", Kind: basetypes.KindFunction},
			}
			for _, node := range nodes {
				node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID = "workspace-filter", "repo-filter", ".", scopeID
				node.InitNodeID()
			}
			source, target := nodes[0].ID, nodes[1].ID
			first := &basetypes.Edge{From: source, To: target, Kind: basetypes.EdgeCalls, SourceFile: "call.go",
				Line: 12, SourceCol: 2, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaArgIndex: 1}}
			second := *first
			second.SourceCol = 8
			second.Meta = map[string]any{basetypes.MetaArgIndex: 2}
			require.NoError(t, store.AddBatchContext(ctx, nodes, []*basetypes.Edge{first, &second}))
			if backend == "sqlite" {
				require.NoError(t, store.(*graph_sqlite.Store).Close())
				db, err := graph_sqlite.Open(databasePath)
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			engine, err := querycompose.NewEngine(ctx, store)
			require.NoError(t, err)
			service, err := New(store, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
			require.NoError(t, err)
			result, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{target},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, Limit: 4, MaxDepth: 4}})
			require.NoError(t, err)
			require.False(t, result.Truncated)
			require.Len(t, result.Paths, 2)
			var slots, columns []int
			var ids []string
			for _, path := range result.Paths {
				require.Equal(t, []string{source, target}, path.NodeIDs)
				require.Len(t, path.Edges, 1)
				slots = append(slots, path.Edges[0].ArgIndex)
				columns = append(columns, path.Edges[0].SourceCol)
				ids = append(ids, path.ID)
			}
			require.ElementsMatch(t, []int{1, 2}, slots)
			require.ElementsMatch(t, []int{2, 8}, columns)
			require.NotEqual(t, ids[0], ids[1])
			raw, err := store.GetOutEdgesContext(ctx, source)
			require.NoError(t, err)
			require.Len(t, raw, 2)
		})
	}
}

// TestPathEvidenceIdentitySeparatesQueryAlternatives prevents distinct paths sharing an evidence ID.
func TestPathEvidenceIdentitySeparatesQueryAlternatives(t *testing.T) {
	base := toolscontract.EdgeInfo{From: "a", To: "b", Kind: basetypes.EdgeCalls,
		Origin: basetypes.OriginASTInferred, ResolutionState: string(basetypes.QueryStateResolved)}
	for _, tt := range []struct {
		name string
		edit func(*toolscontract.EdgeInfo)
	}{
		{"potential", func(e *toolscontract.EdgeInfo) { e.ResolutionState = string(basetypes.QueryStatePotential) }},
		{"receiver", func(e *toolscontract.EdgeInfo) { e.CallReceiverMode = "instance" }},
		{"dynamic_target", func(e *toolscontract.EdgeInfo) { e.DynamicKey = "other" }},
		{"framework_target", func(e *toolscontract.EdgeInfo) { e.FrameworkTargetValueID = "other" }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			other := base
			tt.edit(&other)
			first, err := edgeInfoIdentity([]toolscontract.EdgeInfo{base})
			require.NoError(t, err)
			second, err := edgeInfoIdentity([]toolscontract.EdgeInfo{other})
			require.NoError(t, err)
			require.NotEqual(t, first, second)
		})
	}
}
