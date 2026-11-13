package flowhttp

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/indexprep/valueflow"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

type consumerQueryMetrics struct {
	opens, leases, closes, productions atomic.Int32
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

type consumerCountedProducer struct {
	enrichment.Producer
	metrics *consumerQueryMetrics
}

// Produce counts actual extraction rather than discovery or already-completed upgrade requests.
func (producer consumerCountedProducer) Produce(ctx context.Context, request enrichment.BuildRequest) (*graphquery.EnrichedFactSet, error) {
	producer.metrics.productions.Add(1)
	return producer.Producer.Produce(ctx, request)
}

// TestCrossConsumerQueryReuse measures real SQLite ownership, cache validation and enhancement reuse.
// This small fixture is a core ownership contract and remains enabled in short mode.
func TestCrossConsumerQueryReuse(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"main.go", "go.mod"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "vulndemo", "others", "flow-closure", name))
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
		Producer: func(root string, includeTests bool) enrichment.Producer {
			return consumerCountedProducer{Producer: valueflow.Producer{Root: root, IncludeTestFiles: includeTests}, metrics: metrics}
		},
	}, projects)
	require.NoError(t, err)
	prepared, err := preparer.Prepare(t.Context(), root, false)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, prepared.Close(nil)) })
	state := newWorkspaceState(workspace.Dependencies{})
	state = testWorkspaceState(t, workspace.Connection{Root: root, Index: prepared})
	from := upgradeFixtureNode(t, prepared.Queries, "Driver")
	to := upgradeFixtureNode(t, prepared.Queries, "Sink")
	before := metrics.leases.Load()
	result := assertConsumerPairParity(t, state, toolscontract.FlowPathRequest{SourceIDs: []string{from}, TargetIDs: []string{to},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 12, Limit: 8}})
	require.NotEmpty(t, result.Paths)
	require.Equal(t, int32(3), metrics.leases.Load()-before, "each independent consumer must use exactly one lease")
	require.Equal(t, int32(1), metrics.opens.Load(), "consumers opened another query backend")
	require.Zero(t, metrics.productions.Load(), "a pinned call query must not publish an overlay")
	candidates := []enrichment.FullValueFlowCandidate{{FilePath: "main.go", FunctionID: from, Language: "go"}}
	require.NoError(t, prepared.Enhancement.UpgradeFullValueFlow(t.Context(), candidates))
	produced := metrics.productions.Load()
	require.Positive(t, produced)
	require.ErrorIs(t, prepared.Enhancement.UpgradeFullValueFlow(t.Context(), candidates), toolscontract.ErrCapabilityUnavailable)
	require.Equal(t, produced, metrics.productions.Load(), "completed enhancement was rebuilt")
	require.Equal(t, int32(1), metrics.opens.Load())
	require.Zero(t, metrics.closes.Load(), "borrower closed the composition root's backend")
	require.NoError(t, prepared.Close(nil))
	require.NoError(t, prepared.Close(nil))
	require.Equal(t, int32(1), metrics.closes.Load())
}
