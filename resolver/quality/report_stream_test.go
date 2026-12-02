package quality

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type reportStreamFixture struct {
	graph_store.ContextReader
	err error
}

// StreamEdgeSnapshotContext reuses a row buffer and can fail after valid observations.
func (f reportStreamFixture) StreamEdgeSnapshotContext(_ context.Context, visit func(*basetypes.Edge) error) error {
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}
	if err := visit(edge); err != nil {
		return err
	}
	edge.Origin = basetypes.OriginSpeculative
	if err := visit(edge); err != nil {
		return err
	}
	return f.err
}

// TestResolutionReportStreamDiscardsPartialResults checks aggregation ownership and late errors.
func TestResolutionReportStreamDiscardsPartialResults(t *testing.T) {
	report, err := BuildResolutionReport(t.Context(), reportStreamFixture{})
	require.NoError(t, err)
	require.Equal(t, 2, report.TotalRelations)
	require.Equal(t, map[string]int{basetypes.OriginASTResolved: 1, basetypes.OriginSpeculative: 1}, report.ByOrigin)
	want := errors.New("late decode failure")
	report, err = BuildResolutionReport(t.Context(), reportStreamFixture{err: want})
	require.ErrorIs(t, err, want)
	require.Equal(t, emptyResolutionReport(), report)
}
