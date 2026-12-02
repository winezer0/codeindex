package pipeline

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type graphWithoutResolutionCoordinator struct{ graph_store.ContextGraphWriter }

// TestPipelineRequiresResolutionCoordinator rejects backends that cannot serialize shared mutations.
func TestPipelineRequiresResolutionCoordinator(t *testing.T) {
	graph := graph_memory.New()
	input := Input{Context: t.Context(), Graph: graphWithoutResolutionCoordinator{graph}}
	for name, run := range map[string]func(Input) (Result, error){"local": Run, "cross repository": RunCrossRepoFinalize} {
		t.Run(name, func(t *testing.T) {
			_, err := run(input)
			require.ErrorIs(t, err, graph_store.ErrContextReaderUnavailable)
			nodes, err := graph_store.ReadAllNodesStrict(t.Context(), graph)
			require.NoError(t, err)
			require.Empty(t, nodes)
			edges, err := graph_store.ReadAllEdgesStrict(t.Context(), graph)
			require.NoError(t, err)
			require.Empty(t, edges)
		})
	}
}

// TestPipelineContextBoundaries rejects missing or cancelled work before changing graph facts.
func TestPipelineContextBoundaries(t *testing.T) {
	entries := map[string]func(context.Context, graph_store.ContextGraphWriter) error{
		"local": func(ctx context.Context, graph graph_store.ContextGraphWriter) error {
			_, err := Run(Input{Context: ctx, Graph: graph})
			return err
		},
		"cross repository": func(ctx context.Context, graph graph_store.ContextGraphWriter) error {
			_, err := RunCrossRepoFinalize(Input{Context: ctx, Graph: graph})
			return err
		},
		"contracts": func(ctx context.Context, graph graph_store.ContextGraphWriter) error {
			_, err := ResolveContracts(ContractInput{Context: ctx, Graph: graph})
			return err
		},
	}
	for entry, run := range entries {
		for _, name := range []string{"nil graph", "nil context", "cancelled"} {
			t.Run(entry+"/"+name, func(t *testing.T) {
				graph := graph_memory.New()
				node := &basetypes.Node{ID: "owner", Kind: basetypes.KindFunction, Name: "owner", FilePath: "f.go"}
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
				before := *node
				ctx := t.Context()
				var input graph_store.ContextGraphWriter = graph
				var want error
				switch name {
				case "nil graph":
					input = nil
				case "nil context":
					ctx, want = nil, graph_store.ErrNilContext
				case "cancelled":
					var cancel context.CancelFunc
					ctx, cancel = context.WithCancel(ctx)
					cancel()
					want = context.Canceled
				}
				err := run(ctx, input)
				require.ErrorIs(t, err, want)
				after, err := graph_store.ReadAllNodesStrict(t.Context(), graph)
				require.NoError(t, err)
				require.Equal(t, []*basetypes.Node{&before}, after)
				edges, err := graph_store.ReadAllEdgesStrict(t.Context(), graph)
				require.NoError(t, err)
				require.Empty(t, edges)
			})
		}
	}
}
