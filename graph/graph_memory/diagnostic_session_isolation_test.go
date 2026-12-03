package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestDiagnosticSessionIsolation preserves typed diagnostics across independent fact sessions.
func TestDiagnosticSessionIsolation(t *testing.T) {
	ctx := t.Context()
	g := New()
	want := []basetypes.StageDiagnostic{{Code: basetypes.GapValueDefinitionMissing, Message: "original", Count: 2}}
	node := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: want}}
	require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{node}, nil))
	for _, mutate := range []bool{true, false} {
		require.NoError(t, g.WithContextFactSession(ctx, func(reader graph_store.ContextFactReader) error {
			nodes, err := reader.AllNodesContext(ctx)
			require.NoError(t, err)
			require.Len(t, nodes, 1)
			diagnostics := nodes[0].Meta[basetypes.MetaValueFlowDiagnostics].([]basetypes.StageDiagnostic)
			require.Equal(t, want, diagnostics)
			if mutate {
				diagnostics[0].Message = "changed"
				diagnostics[0].Count = 99
			}
			return nil
		}))
		require.Equal(t, "original", want[0].Message)
		require.Equal(t, 2, want[0].Count)
	}
}

// TestDiagnosticReadSessionShape preserves nil, empty and ordered duplicate diagnostics.
func TestDiagnosticReadSessionShape(t *testing.T) {
	first := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, Message: "first", Count: 2}
	second := basetypes.StageDiagnostic{Code: basetypes.GapOpaqueValueFlow, Message: "second", Count: 3}
	for _, test := range []struct {
		name  string
		items []basetypes.StageDiagnostic
	}{
		{name: "nil"},
		{name: "empty", items: []basetypes.StageDiagnostic{}},
		{name: "ordered duplicates", items: []basetypes.StageDiagnostic{first, second, first}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			g := New()
			node := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: test.items}}
			require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{node}, nil))
			for _, mutate := range []bool{true, false} {
				require.NoError(t, g.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
					nodes, err := reader.AllNodesContext(ctx)
					require.NoError(t, err)
					require.Len(t, nodes, 1)
					got := nodes[0].Meta[basetypes.MetaValueFlowDiagnostics].([]basetypes.StageDiagnostic)
					require.Equal(t, test.items, got)
					if mutate && len(got) > 0 {
						got[0].Message = "changed"
						got[0].Count = 99
					}
					return nil
				}))
			}
			if len(test.items) > 0 {
				require.Equal(t, []basetypes.StageDiagnostic{first, second, first}, test.items)
			}
		})
	}
}
