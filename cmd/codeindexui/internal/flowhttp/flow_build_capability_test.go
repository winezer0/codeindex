package flowhttp

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/shortref"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/internal/testfixture"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// TestWebFlowQueriesReadPublishedIndex verifies both build modes are immutable during queries.
func TestWebFlowQueriesReadPublishedIndex(t *testing.T) {
	for _, mode := range []string{"pair", "neighborhood", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			fixtureRoot, err := testfixture.Path("others/flow-closure")
			require.NoError(t, err)
			for _, name := range []string{"main.go", "go.mod"} {
				data, err := os.ReadFile(filepath.Join(fixtureRoot, name))
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0o600))
			}
			preparer, err := graphadapter.NewLocalPreparer()
			require.NoError(t, err)
			enabled := mode != "disabled"
			prepared, err := preparer.(graphapp.PolicyPreparer).PrepareWithOptions(t.Context(), root, graphapp.PrepareOptions{FullValueFlowEnabled: enabled})
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
			require.Equal(t, enabled, prepared.FullValueFlowEnabled)
			if enabled {
				require.Contains(t, []string{"complete", "partial"}, prepared.FullValueFlowStatus)
			} else {
				require.Equal(t, "disabled", prepared.FullValueFlowStatus)
			}
			source := flowFixtureNode(t, prepared.Queries, "Source")
			sink := flowFixtureNode(t, prepared.Queries, "Sink")
			state := newWorkspaceState(workspace.Dependencies{})
			state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
			input := flowSearchRequest{FromIDs: []string{source}, ToIDs: []string{sink}, Depth: 12, MaxPaths: 8, IncludeDataFlow: true,
				SourceReturnIndexes: map[string][]int{source: {0}}, TargetArgIndexes: map[string][]int{sink: {1}}}
			if mode == "neighborhood" {
				input.ToIDs, input.SourceReturnIndexes, input.TargetArgIndexes = nil, nil, nil
				// An empty call neighborhood must not trigger value-flow expansion.
				input.IncludeCallFlow, input.IncludeDataFlow = true, false
			}
			request := toolscontract.FlowPathRequest{SourceIDs: []string{source}, TargetIDs: []string{sink},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 12, Limit: 8,
					SourceReturnIndexes: map[string][]int{source: {0}}, TargetArgIndexes: map[string][]int{sink: {1}}}}
			before := assertConsumerPairParity(t, state, request)
			published := productionFlowHTTP(t, state, input)
			nodeRef, ok := published.NodeRefs[source]
			require.True(t, ok)
			require.Equal(t, before.SnapshotIdentity, nodeRef.Scope.Snapshot)
			require.NoError(t, prepared.Queries.WithService(t.Context(), func(service *codequery.Service) error {
				nodes, err := service.ResolveRefs(t.Context(), nodeRef.Scope, []toolscontract.ReferenceLookup{{Reference: nodeRef, Kind: shortref.Node}})
				require.NoError(t, err)
				require.Len(t, nodes, 1)
				require.NoError(t, nodes[0].Err)
				require.Equal(t, source, nodes[0].CanonicalID)
				publishedPath := &flowPath{snapshotIdentity: before.SnapshotIdentity, nativePath: toolscontract.GraphPath{NodeIDs: []string{source}}}
				truncatedPath := &flowPath{snapshotIdentity: before.SnapshotIdentity, nativePath: toolscontract.GraphPath{NodeIDs: []string{sink}, Truncated: true}}
				endpoint := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "unresolved"}).ToNodeID()
				truncatedPath.Edges = []*graphview.Relation{{To: endpoint}}
				var refs map[string]toolscontract.ShortReference
				require.NoError(t, publishFlowReferences(t.Context(), service, &refs, nil, []*flowPath{publishedPath, truncatedPath}))
				require.Nil(t, truncatedPath.PathRef)
				endpointRef, found := refs[endpoint]
				require.True(t, found)
				endpoints, err := service.ResolveRefs(t.Context(), endpointRef.Scope, []toolscontract.ReferenceLookup{{Reference: endpointRef, Kind: shortref.Endpoint}})
				require.NoError(t, err)
				require.Len(t, endpoints, 1)
				require.NoError(t, endpoints[0].Err)
				require.Equal(t, endpoint, endpoints[0].CanonicalID)
				body, err := json.Marshal(publishedPath)
				require.NoError(t, err)
				var decoded flowPath
				require.NoError(t, json.Unmarshal(body, &decoded))
				require.NotNil(t, decoded.PathRef)
				resolved, err := service.ResolveRefs(t.Context(), decoded.PathRef.Scope, []toolscontract.ReferenceLookup{{Reference: *decoded.PathRef, Kind: shortref.Path}})
				require.NoError(t, err)
				require.Len(t, resolved, 1)
				require.NoError(t, resolved[0].Err)
				canonicalID, err := toolscontract.EvidencePathID(publishedPath.nativePath)
				require.NoError(t, err)
				require.Equal(t, canonicalID, resolved[0].CanonicalID)
				for _, path := range append(published.Paths, published.DataPaths...) {
					if path.PathRef == nil {
						continue
					}
					paths, err := service.ResolveRefs(t.Context(), path.PathRef.Scope, []toolscontract.ReferenceLookup{{Reference: *path.PathRef, Kind: shortref.Path}})
					require.NoError(t, err)
					require.Len(t, paths, 1)
					require.NoError(t, paths[0].Err)
					require.NotEmpty(t, paths[0].CanonicalID)
				}
				return nil
			}))
			_, callErr := queryFlowNeighborhood(t.Context(), state, toolscontract.FlowNeighborhoodRequest{
				RootIDs: []string{source}, Direction: toolscontract.FlowDirectionForward,
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 24},
			})
			require.NoError(t, callErr)
			if mode == "neighborhood" {
				require.Empty(t, published.DataPairs, "call-only neighborhood must not query data-flow pairs")
			} else {
				require.Len(t, published.DataPairs, 1)
			}
			after := assertConsumerPairParity(t, state, request)
			require.Equal(t, before.SnapshotIdentity, after.SnapshotIdentity)
			require.Equal(t, before.Paths, after.Paths)
			require.Equal(t, before.Gaps, after.Gaps)
		})
	}
}

// productionFlowHTTP exercises the actual route, query entry and response projection.
func productionFlowHTTP(t *testing.T, state *workspace.State, input flowSearchRequest) SearchResponse {
	t.Helper()
	body, err := json.Marshal(input)
	require.NoError(t, err)
	mux := http.NewServeMux()
	(&handler{state: state}).registerTestRoutes(mux)
	response := httpfixture.Serve(mux, http.MethodPost, "/api/codegraph/flow/search", string(body))
	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	var result SearchResponse
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &result))
	return result
}

// flowFixtureNode resolves a parser-owned callable from the immutable published index.
func flowFixtureNode(t *testing.T, owner *codequery.Session, name string) string {
	t.Helper()
	var nodes []toolscontract.NodeInfo
	err := owner.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		nodes, _, err = httpfixture.Nodes(t.Context(), service, toolscontract.NodeCatalogRequest{Text: name}, 30)
		return err
	})
	require.NoError(t, err)
	for _, node := range nodes {
		if node.Name == name {
			return node.ID
		}
	}
	t.Fatalf("callable %s missing", name)
	return ""
}
