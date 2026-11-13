// Package httpfixture assembles test-only workbench dependencies and query owners.
package httpfixture

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// Dependencies creates the existing production index ports for command-local tests.
func Dependencies(t testing.TB, loggers ...*slog.Logger) workspace.Dependencies {
	t.Helper()
	projects, err := graphadapter.NewLocalProjectService()
	if err != nil {
		t.Fatal(err)
	}
	indexes, err := graphadapter.NewLocalLoader()
	if err != nil {
		t.Fatal(err)
	}
	var logger *slog.Logger
	if len(loggers) > 0 {
		logger = loggers[0]
	}
	return workspace.Dependencies{ProjectIndexes: projects, GraphIndexes: indexes, Logger: logger, PublicError: httpapi.PublicErrorText}
}

// State transfers an optional initial connection into one test-owned workspace.
func State(t testing.TB, initial workspace.Connection, configure ...func(*workspace.Dependencies)) *workspace.State {
	t.Helper()
	deps := Dependencies(t)
	deps.Initial = initial
	for _, option := range configure {
		option(&deps)
	}
	return workspace.New(deps)
}

// QueryState binds one explicitly owned native query session to the fixture root.
func QueryState(t testing.TB, source graph_store.ContextReadSessionProvider, root string) *workspace.State {
	t.Helper()
	owner, err := codequery.NewSession(codequery.SessionConfig{Root: root, Source: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return State(t, workspace.Connection{Root: root, Index: &graphapp.PreparedIndex{Queries: owner}})
}

// Connection inspects borrowed resources only for ownership regression tests.
func Connection(state *workspace.State) workspace.Connection {
	view := state.Metadata()
	connection := workspace.Connection{Root: view.Root, DBPath: view.DBPath, IncludeTestFiles: view.IncludeTestFiles}
	_ = state.WithPreparedIndex(context.Background(), func(index *graphapp.PreparedIndex) error { connection.Index = index; return nil })
	return connection
}

// Nodes reads a fixture catalog and fails explicitly if the fixture exceeds one native page.
func Nodes(ctx context.Context, service *codequery.Service, request toolscontract.NodeCatalogRequest, maximum int) ([]toolscontract.NodeInfo, bool, error) {
	request.Limit = toolscontract.MaxCatalogLimit
	if maximum > 0 {
		request.Limit = min(request.Limit, maximum)
	}
	page, err := service.QueryNodes(ctx, request)
	if err == nil && page.Truncated {
		err = fmt.Errorf("fixture node catalog exceeds one page")
	}
	return page.Nodes, page.Truncated, err
}

// Edges reads a fixture relation catalog without duplicating production pagination.
func Edges(ctx context.Context, service *codequery.Service, request toolscontract.EdgeCatalogRequest) ([]toolscontract.EdgeInfo, error) {
	request.Limit = toolscontract.MaxCatalogLimit
	page, err := service.QueryEdges(ctx, request)
	if err == nil && page.Truncated {
		err = fmt.Errorf("fixture edge catalog exceeds one page")
	}
	return page.Edges, err
}
