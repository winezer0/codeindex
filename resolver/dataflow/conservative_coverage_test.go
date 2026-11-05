package dataflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/dataflow/externalflow"
	"github.com/winezer0/parser/basetypes"
)

type coverageFailureGraph struct {
	graph_store.ContextGraphWriter
	readFailure bool
	err         error
}

// EdgesByKindContext exposes storage failures before exact-key replacement.
func (graph coverageFailureGraph) EdgesByKindContext(ctx context.Context, kind basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	if graph.readFailure {
		return nil, graph.err
	}
	return graph.ContextGraphWriter.EdgesByKindContext(ctx, kind)
}

// RemoveEdgesByKeyContext rejects a failed replacement instead of reporting success.
func (graph coverageFailureGraph) RemoveEdgesByKeyContext(context.Context, []basetypes.EdgeKey) (int, error) {
	return 0, graph.err
}

// TestCoveredOpaqueResultFailures keeps backend failures explicit and preserves original facts.
func TestCoveredOpaqueResultFailures(t *testing.T) {
	for _, readFailure := range []bool{true, false} {
		name := "write"
		if readFailure {
			name = "read"
		}
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			sentinel := errors.New("coverage storage failure")
			result := &basetypes.Edge{From: "callee", To: "output", Kind: basetypes.EdgeReturnsTo,
				SourceFile: "flow.go", Line: 2, SourceCol: 1, Meta: map[string]any{
					basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site", basetypes.MetaReturnPosition: 0}}
			edge := graph_store.CloneEdge(result)
			edge.From, edge.Kind, edge.Origin = "input", basetypes.EdgeValueFlow, basetypes.OriginASTInferred
			edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			require.NoError(t, graph.AddEdgeContext(t.Context(), edge))
			pass := conservativeCalls{graph: coverageFailureGraph{graph, readFailure, sentinel},
				covered: externalflow.Coverage{basetypes.StableEdgeSignature(result): true}}
			require.ErrorIs(t, pass.removeCoveredOpaqueResults(t.Context(), []conservativeInvocation{{results: []*basetypes.Edge{result}}}), sentinel)
			incoming, err := graph_store.ReadInEdgesStrict(t.Context(), graph, "output")
			require.NoError(t, err)
			require.Equal(t, []*basetypes.Edge{edge}, incoming)
		})
	}
}

// TestCoveredOpaqueResults checks that refinement removes only the covered actual return dependency.
func TestCoveredOpaqueResults(t *testing.T) {
	for _, name := range []string{"covered", "site", "occurrence", "owner", "file", "line", "column", "slot", "value", "field", "verified", "uncovered", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			result := &basetypes.Edge{From: "callee", To: "result", Kind: basetypes.EdgeReturnsTo,
				SourceFile: "flow.kt", Line: 3, SourceCol: 7, Meta: map[string]any{
					basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site",
					basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaReturnPosition: 0}}
			edge := graph_store.CloneEdge(result)
			edge.From, edge.Kind, edge.Origin = "input", basetypes.EdgeValueFlow, basetypes.OriginASTInferred
			edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			switch name {
			case "site":
				edge.Meta[basetypes.MetaCallSiteID] = "other"
			case "occurrence":
				edge.Meta[basetypes.MetaOccurrenceID] = "other"
			case "owner":
				edge.Meta[basetypes.MetaCallerCallable] = "other"
			case "file":
				edge.SourceFile = "other.kt"
			case "line":
				edge.Line++
			case "column":
				edge.SourceCol++
			case "slot":
				edge.Meta[basetypes.MetaReturnPosition] = 1
			case "value":
				edge.To = "other"
			case "field":
				edge.Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueField
			case "verified":
				delete(edge.Meta, basetypes.MetaValueAssumption)
			}
			require.NoError(t, graph.AddEdgeContext(t.Context(), edge))
			pass := conservativeCalls{graph: graph, covered: externalflow.Coverage{basetypes.StableEdgeSignature(result): name != "uncovered"}}
			ctx := t.Context()
			if name == "cancelled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := pass.removeCoveredOpaqueResults(ctx, []conservativeInvocation{{results: []*basetypes.Edge{result}}})
			if name == "cancelled" {
				require.ErrorIs(t, err, context.Canceled)
				return
			}
			require.NoError(t, err)
			remaining, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
			require.NoError(t, err)
			var actual []basetypes.EdgeKey
			for item := range remaining {
				actual = append(actual, basetypes.EdgeKeyOf(item))
			}
			if name == "covered" {
				require.Empty(t, actual)
			} else {
				require.Equal(t, []basetypes.EdgeKey{basetypes.EdgeKeyOf(edge)}, actual)
			}
		})
	}
}
