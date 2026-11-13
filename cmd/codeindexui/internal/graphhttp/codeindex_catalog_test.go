package graphhttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

type webCatalogPageReader struct {
	*graph_memory.Graph
	calls     int
	failAfter int
	failure   error
	mutate    bool
}

// QueryNodesContext can fail or change identity after a real first page has been read.
func (r *webCatalogPageReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	r.calls++
	if r.failAfter > 0 && r.calls > r.failAfter {
		return nil, r.failure
	}
	page, err := r.Graph.QueryNodesContext(ctx, query)
	if err == nil && r.mutate && r.calls == 1 {
		err = r.Graph.AddNodeContext(ctx, &basetypes.Node{ID: "new-node", Name: "new-node", Kind: basetypes.KindFile})
	}
	return page, err
}

// TestCollectCodeIndexNodesPages distinguishes an exact final page from host truncation.
func TestCollectCodeIndexNodesPages(t *testing.T) {
	graph := graph_memory.New()
	nodes := make([]*basetypes.Node, toolscontract.MaxCatalogLimit+1)
	for index := range nodes {
		id := fmt.Sprintf("file-%05d", index)
		nodes[index] = &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFile, FilePath: id}
	}
	require.NoError(t, graph.AddBatchContext(t.Context(), nodes, nil))
	for _, tc := range []struct {
		name      string
		maximum   int
		count     int
		truncated bool
	}{
		{name: "one page cap", maximum: toolscontract.MaxCatalogLimit, count: toolscontract.MaxCatalogLimit, truncated: true},
		{name: "exact final page", maximum: len(nodes), count: len(nodes)},
		{name: "complete scan", count: len(nodes)},
		{name: "small cap", maximum: 2, count: 2, truncated: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := webQueryServer(t, httpfixture.WebCatalogSource{Reader: graph})
			err := server.state.WithConnectionService(t.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
				got, truncated, err := collectCodeIndexNodes(t.Context(), service, toolscontract.NodeCatalogRequest{Kinds: []basetypes.NodeKind{basetypes.KindFile}}, tc.maximum)
				if err != nil {
					return err
				}
				require.Len(t, got, tc.count)
				require.Equal(t, tc.truncated, truncated)
				require.Equal(t, "file-00000", got[0].ID)
				require.Equal(t, fmt.Sprintf("file-%05d", tc.count-1), got[len(got)-1].ID)
				return nil
			})
			require.NoError(t, err)
		})
	}
}

// TestCollectCodeIndexNodesFailures never publishes a successful prefix after continuation failure.
func TestCollectCodeIndexNodesFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate bool
	}{
		{name: "backend error"}, {name: "revision changed", mutate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			graph := graph_memory.New()
			nodes := make([]*basetypes.Node, toolscontract.MaxCatalogLimit+1)
			for index := range nodes {
				nodes[index] = &basetypes.Node{ID: fmt.Sprintf("node-%d", index), Kind: basetypes.KindLocal}
			}
			require.NoError(t, graph.AddBatchContext(t.Context(), nodes, nil))
			failure := errors.New("next catalog page failed")
			reader := &webCatalogPageReader{Graph: graph, failure: failure, failAfter: 1, mutate: tc.mutate}
			server := webQueryServer(t, httpfixture.WebCatalogSource{Reader: reader})
			want := failure
			if tc.mutate {
				want = toolscontract.ErrRevisionMismatch
			}
			err := server.state.WithConnectionService(t.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
				got, truncated, err := collectCodeIndexNodes(t.Context(), service, toolscontract.NodeCatalogRequest{}, 0)
				require.Nil(t, got)
				require.False(t, truncated)
				return err
			})
			require.ErrorIs(t, err, want)
		})
	}
}

// TestPublicCatalogRoutesRequireOwner rejects legacy-only injection instead of rebuilding a query owner.
func TestPublicCatalogRoutesRequireOwner(t *testing.T) {
	for _, path := range []string{"/api/codegraph/status", "/api/codegraph/stats", "/api/codegraph/files"} {
		t.Run(path, func(t *testing.T) {
			server := &handler{state: newWorkspaceState(workspace.Dependencies{})}
			server.state = testWorkspaceState(t, workspace.Connection{Index: &graphapp.PreparedIndex{}})
			mux := http.NewServeMux()
			server.registerTestRoutes(mux)
			response := httpfixture.Serve(mux, "GET", path, "")
			require.Equal(t, 500, response.Code)
			require.JSONEq(t, `{"error":"internal server error"}`, response.Body.String())
		})
	}
	state := newWorkspaceState(workspace.Dependencies{})
	err := state.WithCodeIndexService(t.Context(), func(*codequery.Service) error {
		t.Fatal("missing owner admitted a callback")
		return nil
	})
	require.ErrorIs(t, err, toolscontract.ErrCapabilityUnavailable)
}

var _ graph_store.ContextReader = (*webCatalogPageReader)(nil)
