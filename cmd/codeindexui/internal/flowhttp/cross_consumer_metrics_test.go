package flowhttp

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/internal/testfixture"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

type consumerQueryMetrics struct {
	opens, leases, closes atomic.Int32
}

type consumerCountedBackend struct {
	codequery.PublicationBackend
	metrics *consumerQueryMetrics
}

// WithContextReadSession counts real backend leases without wrapping or reducing reader capabilities.
func (backend consumerCountedBackend) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	backend.metrics.leases.Add(1)
	return backend.PublicationBackend.WithContextReadSession(ctx, fn)
}

// Close counts ownership release while retaining the backend's real close result.
func (backend consumerCountedBackend) Close() error {
	backend.metrics.closes.Add(1)
	return backend.PublicationBackend.Close()
}

// TestCrossConsumerQueryReuse measures real SQLite ownership and read-only query reuse.
// This small fixture is a core ownership contract and remains enabled in short mode.
func TestCrossConsumerQueryReuse(t *testing.T) {
	root := t.TempDir()
	fixtureRoot, err := testfixture.Path("others/flow-closure")
	require.NoError(t, err)
	for _, name := range []string{"main.go", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(fixtureRoot, name))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(root, name), data, 0o600))
	}
	metrics := &consumerQueryMetrics{}
	projects, err := graphadapter.NewLocalProjectService()
	require.NoError(t, err)
	preparer, err := graphapp.NewService(graphapp.Dependencies{
		Open: func(_ context.Context, path string) (codequery.PublicationBackend, error) {
			backend, err := graph_sqlite.OpenReadOnlyValidated(path)
			if err != nil {
				return nil, err
			}
			metrics.opens.Add(1)
			return consumerCountedBackend{PublicationBackend: backend, metrics: metrics}, nil
		},
	}, projects)
	require.NoError(t, err)
	prepared, err := preparer.Prepare(t.Context(), root, false)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
	state := newWorkspaceState(workspace.Dependencies{})
	state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
	from := flowFixtureNode(t, prepared.Queries, "Driver")
	to := flowFixtureNode(t, prepared.Queries, "Sink")
	before := metrics.leases.Load()
	result := assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: []string{from}, TargetIDs: []string{to},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 12, Limit: 8}})
	require.NotEmpty(t, result.Paths)
	require.Equal(t, int32(3), metrics.leases.Load()-before, "each independent consumer must use exactly one lease")
	require.Equal(t, int32(1), metrics.opens.Load(), "consumers opened another query backend")
	require.Zero(t, metrics.closes.Load(), "borrower closed the composition root's backend")
	require.NoError(t, prepared.Close(nil))
	require.NoError(t, prepared.Close(nil))
	require.Equal(t, int32(1), metrics.closes.Load())
}
