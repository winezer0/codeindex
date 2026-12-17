package flowhttp

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type queryStub struct {
	t             *testing.T
	pairs         []toolscontract.FlowPathRequest
	neighborhoods []toolscontract.FlowNeighborhoodRequest
	readActive    bool
	err           error
	result        toolscontract.FlowNeighborhoodResult
}

func (stub *queryStub) QueryFlowPaths(_ context.Context, request toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	require.True(stub.t, stub.readActive, "flow query must use the prepared index read lease")
	stub.pairs = append(stub.pairs, request)
	return toolscontract.FlowPathResult{}, stub.err
}

func (stub *queryStub) QueryFlowNeighborhood(_ context.Context, request toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	require.True(stub.t, stub.readActive, "flow query must use the prepared index read lease")
	stub.neighborhoods = append(stub.neighborhoods, request)
	return stub.result, stub.err
}

func (stub *queryStub) resources() nativeFlowResources {
	return nativeFlowResources{read: func(ctx context.Context, fn func(nativeFlowReader) error) error {
		stub.readActive = true
		defer func() { stub.readActive = false }()
		return fn(stub)
	}}
}

func TestNativeFlowQueriesReadOnePublishedSnapshot(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		t.Run(map[bool]string{false: "unpinned", true: "pinned"}[pinned], func(t *testing.T) {
			stub := &queryStub{t: t}
			pair := toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink"},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 3, ScanBudget: 17}}
			neighborhood := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"source"}, Direction: toolscontract.FlowDirectionReverse,
				FlowQueryOptions: pair.FlowQueryOptions}
			if pinned {
				pair.ExpectedRevision, neighborhood.ExpectedRevision = "frozen", "frozen"
			}
			var gotPair toolscontract.FlowPathResult
			err := stub.resources().read(t.Context(), func(reader nativeFlowReader) error {
				var err error
				gotPair, err = reader.QueryFlowPaths(t.Context(), pair)
				return err
			})
			require.NoError(t, err)
			var gotNeighborhood toolscontract.FlowNeighborhoodResult
			err = stub.resources().read(t.Context(), func(reader nativeFlowReader) error {
				var err error
				gotNeighborhood, err = reader.QueryFlowNeighborhood(t.Context(), neighborhood)
				return err
			})
			require.NoError(t, err)
			require.Len(t, stub.pairs, 1)
			require.Equal(t, pair, stub.pairs[0])
			require.Len(t, stub.neighborhoods, 1)
			require.Equal(t, neighborhood, stub.neighborhoods[0])
			require.Empty(t, gotPair.Paths)
			require.Empty(t, gotNeighborhood.Paths)
		})
	}
}

func TestNativeFlowQueryFailureRemainsVisible(t *testing.T) {
	failure := errors.New("index read failed")
	stub := &queryStub{t: t, err: failure}
	err := stub.resources().read(t.Context(), func(reader nativeFlowReader) error {
		_, err := reader.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint}})
		return err
	})
	require.ErrorIs(t, err, failure)
	require.Len(t, stub.pairs, 1)
}

func TestNativeFlowQueryPreservesTruncationAndGaps(t *testing.T) {
	stub := &queryStub{t: t, result: toolscontract.FlowNeighborhoodResult{FlowEvidence: toolscontract.FlowEvidence{
		Truncated: true, TruncationReasons: []string{graphquery.TruncationMaxDepth},
		Gaps: []toolscontract.Gap{{ID: graphquery.GapCallerMissing, Code: graphquery.GapCallerMissing}},
	}}}
	err := stub.resources().read(t.Context(), func(reader nativeFlowReader) error {
		result, err := reader.QueryFlowNeighborhood(t.Context(), toolscontract.FlowNeighborhoodRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall}})
		require.Equal(t, stub.result, result)
		return err
	})
	require.NoError(t, err)
}
