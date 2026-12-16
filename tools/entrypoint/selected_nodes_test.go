package entrypoint

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveNodesExecutionContracts requires both a callable binding and an execution-provider contract.
func TestResolveNodesExecutionContracts(t *testing.T) {
	for _, protocol := range []string{basetypes.ContractHTTP, basetypes.ContractGRPC, basetypes.ContractGraphQL, basetypes.ContractWS, basetypes.ContractThrift, basetypes.ContractOpenAPI, basetypes.ContractTopic, basetypes.ContractDI, basetypes.ContractEnv, basetypes.ContractDependency, "custom"} {
		for _, role := range []string{basetypes.ContractRoleProvider, basetypes.ContractRoleConsumer} {
			t.Run(protocol+"/"+role, func(t *testing.T) {
				store := graph_memory.New()
				handler := testNode("handler", basetypes.KindClosure, "callback", "worker.go", 1)
				contract := testNode("contract", basetypes.KindContract, protocol, "worker.go", 2)
				contract.Meta = map[string]any{basetypes.MetaContractType: protocol, basetypes.MetaRole: role}
				require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{handler, contract}, []*basetypes.Edge{testEdge(handler.ID, contract.ID, basetypes.EdgeProvides, 1)}))
				resolver := NewResolver(store)
				selected, err := resolver.ResolveNodes(t.Context(), toolscontract.FindEntrypointsRequest{}, []string{handler.ID, handler.ID, "", "missing"})
				require.NoError(t, err)
				catalog, _, _, err := resolver.Resolve(t.Context(), toolscontract.FindEntrypointsRequest{})
				require.NoError(t, err)
				require.Equal(t, catalog, selected)
				allowed := role == basetypes.ContractRoleProvider && (protocol == basetypes.ContractHTTP || protocol == basetypes.ContractGRPC || protocol == basetypes.ContractGraphQL || protocol == basetypes.ContractWS || protocol == basetypes.ContractThrift || protocol == basetypes.ContractOpenAPI)
				if !allowed {
					require.Empty(t, selected)
					return
				}
				require.Len(t, selected, 1)
				expectedID, category, kind := handler.ID, toolscontract.EntrypointCategoryContract, toolscontract.EntrypointKindContractPrefix+protocol
				if protocol == basetypes.ContractHTTP {
					expectedID, category, kind = contract.ID, toolscontract.EntrypointCategoryRoute, "api"
				}
				require.Equal(t, expectedID, selected[0].Node.ID)
				require.Equal(t, category, selected[0].Category)
				require.Equal(t, []string{kind}, selected[0].Kinds)
				require.Equal(t, []toolscontract.EntrypointEvidence{{Type: "provides", Detail: protocol, SourceNode: handler.ID, ContractNode: contract.ID, EdgeKind: string(basetypes.EdgeProvides)}}, selected[0].Evidence)
			})
		}
	}
}

// TestResolveNodesRuntimeAndScope reuses canonical annotation and module rules without promoting public names.
func TestResolveNodesRuntimeAndScope(t *testing.T) {
	for _, tc := range []struct{ annotation, kind string }{
		{"Scheduled", "runtime:scheduled"}, {"EventListener", "runtime:event"}, {"JmsListener", "runtime:message"},
		{"PostConstruct", "runtime:init"}, {"PreDestroy", "runtime:destroy"}, {"GetMapping", ""}, {"Unrelated", ""},
	} {
		t.Run(tc.annotation, func(t *testing.T) {
			store := graph_memory.New()
			handler := testNode("handler", basetypes.KindMethod, "PublicHandler", "service.java", 1)
			handler.Language, handler.ProjectID = basetypes.LanguageJava, "owned"
			annotation := testNode("annotation", basetypes.KindType, tc.annotation, "service.java", 1)
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{handler, annotation}, []*basetypes.Edge{testEdge(handler.ID, annotation.ID, basetypes.EdgeAnnotated, 1)}))
			resolver := NewResolver(store)
			got, err := resolver.ResolveNodes(t.Context(), toolscontract.FindEntrypointsRequest{ProjectID: "owned"}, []string{handler.ID})
			require.NoError(t, err)
			if tc.kind == "" {
				require.Empty(t, got)
			} else {
				require.Equal(t, []string{tc.kind}, got[0].Kinds)
			}
			outside, err := resolver.ResolveNodes(t.Context(), toolscontract.FindEntrypointsRequest{ProjectID: "other"}, []string{handler.ID})
			require.NoError(t, err)
			require.Empty(t, outside)
		})
	}
	store := graph_memory.New()
	module := &basetypes.Node{ID: "module", Kind: basetypes.KindFile, FilePath: "app/__main__.py", Language: basetypes.LanguagePython}
	require.NoError(t, store.AddNodeContext(t.Context(), module))
	for _, include := range []bool{false, true} {
		got, err := NewResolver(store).ResolveNodes(t.Context(), toolscontract.FindEntrypointsRequest{IncludeModules: include}, []string{module.ID})
		require.NoError(t, err)
		if include {
			require.Equal(t, []string{"python:module"}, got[0].Kinds)
		} else {
			require.Empty(t, got)
		}
	}
}

// selectedNodeReader rejects broad catalog access by embedding only the required read interface.
type selectedNodeReader struct {
	graph_store.ContextReader
	fail     string
	calls    int
	err      error
	requests [][]string
}

// AllNodesContext rejects unrelated full-graph discovery.
func (r *selectedNodeReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	return nil, errors.New("unexpected full node scan")
}

// NodesByKindContext rejects unrelated kind catalogs.
func (r *selectedNodeReader) NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error) {
	return nil, errors.New("unexpected node catalog scan")
}

// EdgesByKindContext rejects unrelated relationship catalogs.
func (r *selectedNodeReader) EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	return nil, errors.New("unexpected edge catalog scan")
}

// GetNodesByIDsContext records exact node lookups and injects backend failures.
func (r *selectedNodeReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	r.calls++
	r.requests = append(r.requests, append([]string(nil), ids...))
	if r.fail == "nodes" || (r.fail == "targets" && r.calls > 1) {
		return nil, r.err
	}
	return r.ContextReader.GetNodesByIDsContext(ctx, ids)
}

// GetOutEdgesByNodeIDsContext reads only adjacency owned by selected nodes.
func (r *selectedNodeReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if r.fail == "edges" {
		return nil, r.err
	}
	return r.ContextReader.GetOutEdgesByNodeIDsContext(ctx, ids)
}

// TestResolveNodesBoundedReadsAndFailures preserves cancellation and backend failures without catalog fallback.
func TestResolveNodesBoundedReadsAndFailures(t *testing.T) {
	store := graph_memory.New()
	main := testNode("main", basetypes.KindFunction, "main", "main.go", 1)
	main.PkgName, main.ArgCount = "main", basetypes.ArityPtr(basetypes.ExactArity(0))
	require.NoError(t, store.AddNodeContext(t.Context(), main))
	for _, fail := range []string{"", "nodes", "edges", "targets"} {
		t.Run(fail, func(t *testing.T) {
			reader := &selectedNodeReader{ContextReader: store, fail: fail, err: errors.New("backend failed")}
			got, err := NewResolver(reader).ResolveNodes(t.Context(), toolscontract.FindEntrypointsRequest{}, []string{"main", "main"})
			if fail != "" {
				require.ErrorIs(t, err, reader.err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{"main"}, reader.requests[0])
			require.Equal(t, []string{"go:main"}, got[0].Kinds)
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, ids := range [][]string{nil, {"main"}} {
		_, err := NewResolver(store).ResolveNodes(ctx, toolscontract.FindEntrypointsRequest{}, ids)
		require.ErrorIs(t, err, context.Canceled)
	}
}
