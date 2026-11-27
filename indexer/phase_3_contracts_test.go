package indexer

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	resolverpipeline "github.com/winezer0/codeindex/resolver/pipeline"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveContracts_BasicMatching(t *testing.T) {
	idx := newGraphTestIndexer(t)
	useMinimalPrecontext(t, idx)
	addContractFact(idx, "provider-contract", "http::GET::/api/users", contractmodel.RoleProvider, "provider1", "srv.go")
	addContractFact(idx, "consumer-contract", "http::GET::/api/users", contractmodel.RoleConsumer, "consumer1", "cli.go")
	resolveTestContracts(idx)
	found := false
	for _, e := range graph_testutil.AllEdges(t, context.Background(), idx.graph) {
		if e.Kind == basetypes.EdgeMatches && e.From == "consumer-contract" && e.To == "provider-contract" {
			found = true
			break
		}
	}
	assert.True(t, found, "should create consumer contract to provider contract match edge")
}
func TestResolveContracts_NoContractFacts(t *testing.T) {
	idx := newGraphTestIndexer(t)
	useMinimalPrecontext(t, idx)
	require.NotPanics(t, func() {
		resolveTestContracts(idx)
	})
}
func TestResolveContracts_OrphanBinding(t *testing.T) {
	idx := newGraphTestIndexer(t)
	useMinimalPrecontext(t, idx)
	addContractFact(idx, "provider-contract", "http::POST::/api/users", contractmodel.RoleProvider, "srv", "srv.go")
	addContractFact(idx, "consumer-contract", "http::POST::/api/users", contractmodel.RoleConsumer, "", "cli.go")
	idx.graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "target_fn", Kind: basetypes.KindFunction, Name: "PostUser"})
	require.NotPanics(t, func() {
		resolveTestContracts(idx)
	})
}
func TestResolveContracts_SelfPairing(t *testing.T) {
	idx := newGraphTestIndexer(t)
	useMinimalPrecontext(t, idx)
	addContractFact(idx, "provider-contract", "http::GET::/self", contractmodel.RoleProvider, "same", "srv.go")
	addContractFact(idx, "consumer-contract", "http::GET::/self", contractmodel.RoleConsumer, "same", "cli.go")
	resolveTestContracts(idx)
	for _, e := range graph_testutil.AllEdges(t, context.Background(), idx.graph) {
		if e.Kind == basetypes.EdgeMatches {
			assert.NotEqual(t, e.From, e.To, "should not create self-pairing edge")
		}
	}
}
func TestResolveContracts_WrapperInlining(t *testing.T) {
	idx := newGraphTestIndexer(t)
	useMinimalPrecontext(t, idx)
	addContractFact(idx, "consumer-contract", "http::GET::/api/{param}", contractmodel.RoleConsumer, "wrapper", "cli.go")
	require.NotPanics(t, func() {
		resolveTestContracts(idx)
	})
}
func addContractFact(idx *Indexer, nodeID, contractID string, role contractmodel.Role, symbolID, filePath string) {
	idx.graph.AddNodeContext(context.Background(), &basetypes.Node{
		ID:       nodeID,
		Kind:     basetypes.KindContract,
		Name:     contractID,
		FilePath: filePath,
		Meta: map[string]any{
			basetypes.MetaContractID:   contractID,
			basetypes.MetaContractType: string(contractmodel.ContractHTTP),
			basetypes.MetaRole:         string(role),
			basetypes.MetaContractMeta: map[string]any{
				basetypes.MetaPath:   contractPath(contractID),
				basetypes.MetaMethod: contractMethod(contractID),
			},
		},
	})
	if symbolID == "" {
		return
	}
	kind := basetypes.EdgeConsumes
	if role == contractmodel.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	idx.graph.AddEdgeContext(context.Background(), &basetypes.Edge{From: symbolID, To: nodeID, Kind: kind, SourceFile: filePath})
}
func resolveTestContracts(idx *Indexer) {
	repo := idx.prectx.Repo
	resolverpipeline.ResolveContracts(resolverpipeline.ContractInput{
		Context:    context.Background(),
		Graph:      idx.graph,
		RepoPrefix: repo.RepoPrefix,
		RootPath:   repo.RootPath,
	})
}
func contractMethod(contractID string) string {
	if contractID == "http::POST::/api/users" {
		return "POST"
	}
	return "GET"
}
func contractPath(contractID string) string {
	switch contractID {
	case "http::GET::/self":
		return "/self"
	case "http::GET::/api/{param}":
		return "/api/{param}"
	default:
		return "/api/users"
	}
}
