package queryserv

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestEntryNeighborhoodBackendsAndRoundTrip preserves entry paths, missing entry branches and durable receipts.
func TestEntryNeighborhoodBackendsAndRoundTrip(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			service, ids := entryNeighborhoodService(t, backend)
			got, err := service.QueryFlowNeighborhood(t.Context(), entryNeighborhoodRequest(ids))
			require.NoError(t, err)
			require.NotNil(t, got.EntrypointDiscovery)
			require.Equal(t, 1, got.EntrypointDiscovery.KnownCount)
			require.Equal(t, map[string]int{"go:main": 1}, got.EntrypointDiscovery.KindCounts)
			require.True(t, got.EntrypointDiscovery.CoverageUnknown)
			require.False(t, got.EntrypointDiscovery.Truncated)
			require.False(t, got.Truncated)
			paths := make(map[string][]string)
			for _, path := range got.Paths {
				paths[path.NodeIDs[0]] = path.NodeIDs
				require.Equal(t, toolscontract.FlowPathExecutionOnly, path.Classification)
			}
			require.Equal(t, map[string][]string{ids["entry"]: {ids["entry"], ids["middle"], ids["sink"]}, ids["unknown"]: {ids["unknown"], ids["sink"]}}, paths)
			unknown := false
			for _, gap := range got.Gaps {
				if gap.Code == toolscontract.GapEntrypointUnknown {
					unknown = true
					require.Equal(t, ids["unknown"], gap.BreakpointNodeID)
					require.Equal(t, []string{ids["sink"], ids["unknown"]}, gap.PrefixNodeIDs)
					require.Contains(t, got.Roots[0].GapIDs, gap.ID)
				}
			}
			require.True(t, unknown)
			wire, err := json.Marshal(got)
			require.NoError(t, err)
			var reopened toolscontract.FlowNeighborhoodResult
			require.NoError(t, json.Unmarshal(wire, &reopened))
			reopenedWire, err := json.Marshal(reopened)
			require.NoError(t, err)
			require.Equal(t, string(wire), string(reopenedWire))
		})
	}
}

// TestEntryNeighborhoodContractKinds stops at actual route and provider bindings despite unrelated catalog noise.
func TestEntryNeighborhoodContractKinds(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, protocol := range []string{basetypes.ContractHTTP, basetypes.ContractGRPC, basetypes.ContractTopic} {
			t.Run(backend+"/"+protocol, func(t *testing.T) {
				var store graph_store.ContextGraphWriter = graph_memory.New()
				if backend == "sqlite" {
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "contracts.db"))
					require.NoError(t, err)
					registerQuerySQLiteContract(t, db)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					store = db
				}
				nodes := []*basetypes.Node{
					{ID: "handler", Name: "Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
					{ID: "contract", Name: "endpoint", Kind: basetypes.KindContract, Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaContractType: protocol, basetypes.MetaRole: basetypes.ContractRoleProvider}},
					{ID: "sink", Name: "sink", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
				}
				for i := 0; i < 2000; i++ {
					nodes = append(nodes, &basetypes.Node{ID: fmt.Sprintf("noise-%d", i), Name: fmt.Sprintf("noise%d", i), Kind: basetypes.KindFunction, Language: basetypes.LanguageGo})
				}
				edges := []*basetypes.Edge{{From: "handler", To: "contract", Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved}, {From: "handler", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}
				applyQuerySQLiteScope(t, nodes, edges)
				require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
				service, err := NewService(store.(graph_store.ContextReader))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, service.CloseSourceOperations()) })
				request := entryNeighborhoodRequest(map[string]string{"sink": nodes[2].ID})
				request.MaxStates = 8
				got, err := service.QueryFlowNeighborhood(t.Context(), request)
				require.NoError(t, err)
				require.False(t, got.Truncated)
				require.LessOrEqual(t, got.EntrypointDiscovery.ScannedNodes, 3)
				if protocol == basetypes.ContractTopic {
					require.Zero(t, got.EntrypointDiscovery.KnownCount, "a topic publisher is not a message callback")
					require.Equal(t, toolscontract.GapEntrypointUnknown, got.Gaps[0].Code)
					return
				}
				require.Equal(t, 1, got.EntrypointDiscovery.KnownCount)
				want, kind := []string{nodes[0].ID, nodes[2].ID}, "contract:grpc"
				if protocol == basetypes.ContractHTTP {
					want, kind = []string{nodes[1].ID, nodes[0].ID, nodes[2].ID}, "api"
				}
				require.Len(t, got.Paths, 1)
				require.Equal(t, want, got.Paths[0].NodeIDs)
				require.Equal(t, toolscontract.FlowPathExecutionOnly, got.Paths[0].Classification)
				require.Equal(t, map[string]int{kind: 1}, got.EntrypointDiscovery.KindCounts)
				require.Empty(t, got.Gaps)
			})
		}
	}
}

// TestEntryNeighborhoodDiscoveryLossAndExhaustion charges classification to the bounded search rather than scanning unrelated nodes.
func TestEntryNeighborhoodDiscoveryLossAndExhaustion(t *testing.T) {
	service, ids := entryNeighborhoodService(t, "memory")
	for _, states := range []int{1, 100} {
		request := entryNeighborhoodRequest(ids)
		request.MaxNodes, request.MaxStates = 1, states
		got, err := service.QueryFlowNeighborhood(t.Context(), request)
		require.NoError(t, err)
		require.Equal(t, got.Truncated, got.EntrypointDiscovery.Truncated)
		codes := make([]string, 0, len(got.Gaps))
		for _, gap := range got.Gaps {
			codes = append(codes, gap.Code)
		}
		if states == 1 {
			require.Equal(t, 1, got.EntrypointDiscovery.ScannedNodes)
			require.True(t, got.Truncated)
			require.NotEmpty(t, got.Paths)
			require.Contains(t, codes, "state_budget")
			require.NotEqual(t, toolscontract.FlowRootNoPath, got.Roots[0].State)
		} else {
			require.Positive(t, got.EntrypointDiscovery.KnownCount)
		}
	}
}

// TestEntryNeighborhoodValidationAndIsolation rejects unsupported profiles and retains operations without callers.
func TestEntryNeighborhoodValidationAndIsolation(t *testing.T) {
	service, ids := entryNeighborhoodService(t, "memory")
	request := entryNeighborhoodRequest(ids)
	request.RootIDs = []string{ids["isolated"]}
	got, err := service.QueryFlowNeighborhood(t.Context(), request)
	require.NoError(t, err)
	require.Empty(t, got.Paths)
	require.Equal(t, toolscontract.FlowRootNoPath, got.Roots[0].State)
	require.Equal(t, toolscontract.GapEntrypointUnknown, got.Gaps[0].Code)
	request.Direction = toolscontract.FlowDirectionForward
	_, err = service.QueryFlowNeighborhood(t.Context(), request)
	require.True(t, errors.Is(err, toolscontract.ErrInvalidFlowQuery))
	request.Direction, request.Profile = toolscontract.FlowDirectionReverse, basetypes.FlowTaint
	_, err = service.QueryFlowNeighborhood(t.Context(), request)
	require.ErrorIs(t, err, toolscontract.ErrInvalidFlowQuery)
}

// entryNeighborhoodRequest selects the explicit audit policy over a shared call query.
func entryNeighborhoodRequest(ids map[string]string) toolscontract.FlowNeighborhoodRequest {
	return toolscontract.FlowNeighborhoodRequest{RootIDs: []string{ids["sink"]}, Direction: toolscontract.FlowDirectionReverse, StopAtEntrypoints: true,
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, Limit: 8, MaxDepth: 8, MaxStates: 100}}
}

// entryNeighborhoodService builds deterministic backend facts independently of language extraction.
func entryNeighborhoodService(t *testing.T, backend string) (*Service, map[string]string) {
	t.Helper()
	var store graph_store.ContextGraphWriter = graph_memory.New()
	if backend == "sqlite" {
		db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "entries.db"))
		require.NoError(t, err)
		registerQuerySQLiteContract(t, db)
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		store = db
	}
	zero := 0
	nodes := []*basetypes.Node{
		{ID: "entry", Name: "main", PkgName: "main", Language: basetypes.LanguageGo, Kind: basetypes.KindFunction, ArgCount: &basetypes.ArityRange{Min: 0, Max: &zero}},
		{ID: "middle", Name: "middle", Language: basetypes.LanguageGo, Kind: basetypes.KindFunction},
		{ID: "sink", Name: "sink", Language: basetypes.LanguageGo, Kind: basetypes.KindFunction},
		{ID: "unknown", Name: "unknown", Language: basetypes.LanguageGo, Kind: basetypes.KindFunction},
		{ID: "upstream", Name: "upstream", Language: basetypes.LanguageGo, Kind: basetypes.KindFunction},
		{ID: "isolated", Name: "isolated", Language: basetypes.LanguageGo, Kind: basetypes.KindFunction},
	}
	var edges []*basetypes.Edge
	for _, pair := range [][2]string{{"upstream", "entry"}, {"entry", "middle"}, {"middle", "sink"}, {"unknown", "sink"}} {
		edges = append(edges, &basetypes.Edge{From: pair[0], To: pair[1], Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
	}
	names := make([]string, len(nodes))
	for index, node := range nodes {
		names[index] = node.ID
	}
	applyQuerySQLiteScope(t, nodes, edges)
	ids := make(map[string]string, len(nodes))
	for index, node := range nodes {
		ids[names[index]] = node.ID
	}
	require.NoError(t, store.AddBatchContext(t.Context(), nodes, edges))
	reader, ok := store.(graph_store.ContextReader)
	require.True(t, ok)
	service, err := NewService(reader)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, service.CloseSourceOperations()) })
	return service, ids
}
