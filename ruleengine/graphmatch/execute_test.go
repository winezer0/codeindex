package graphmatch

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type executionSource struct {
	preparationSource
	paths         int
	neighborhoods int
	queryError    error
}

// QueryFlowPaths verifies the preparation snapshot is pinned in the actual query.
func (source *executionSource) QueryFlowPaths(_ context.Context, request toolscontract.FlowPathRequest) (toolscontract.FlowPathResult, error) {
	source.paths++
	if request.ExpectedSnapshotIdentity != "snapshot" {
		panic("missing preparation snapshot")
	}
	return toolscontract.FlowPathResult{FlowEvidence: executionEvidence(), Pairs: []toolscontract.FlowPairResult{{SourceID: "Source", TargetID: "Sink", State: toolscontract.FlowPairFound, PathIDs: []string{"path"}}}}, source.queryError
}

// QueryFlowNeighborhood returns the canonical natural-order path for either frontier.
func (source *executionSource) QueryFlowNeighborhood(_ context.Context, request toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error) {
	source.neighborhoods++
	if request.ExpectedSnapshotIdentity != "snapshot" {
		panic("missing preparation snapshot")
	}
	return toolscontract.FlowNeighborhoodResult{FlowEvidence: executionEvidence(), Direction: request.Direction}, source.queryError
}

// executionEvidence provides all nodes directly, requiring no second graph read.
func executionEvidence() toolscontract.FlowEvidence {
	return toolscontract.FlowEvidence{SnapshotIdentity: "snapshot", Nodes: []toolscontract.NodeInfo{{ID: "Source"}, {ID: "Sink"}}, Paths: []toolscontract.GraphPath{{ID: "path", NodeIDs: []string{"Source", "Sink"}, Edges: []toolscontract.EdgeInfo{{From: "Source", To: "Sink"}}}}}
}

// newExecutionSource resolves both selectors against the same immutable catalog.
func newExecutionSource() *executionSource {
	source := &executionSource{}
	source.resolve = func(request toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
		return exactResolution(toolscontract.NodeInfo{ID: request.Query, Name: request.Query, Kind: basetypes.KindFunction}), nil
	}
	source.nodes = func(toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error) {
		return toolscontract.NodeCatalogResult{CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "snapshot"}, Nodes: []toolscontract.NodeInfo{{ID: "Sink", Name: "Sink", Kind: basetypes.KindFunction}}}, nil
	}
	return source
}

// TestExecute composes native preparation, flow and materialization for all NODE endpoint shapes.
func TestExecute(t *testing.T) {
	failure := errors.New("query interrupted")
	for _, name := range []string{"pair", "source", "sink", "partial_query", "no_sources", "no_sinks", "incomplete_pair", "incomplete_source", "foreign_expected", "preparation_error"} {
		t.Run(name, func(t *testing.T) {
			source := newExecutionSource()
			current := &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeCF, Sources: []string{"Source"}, Sinks: []string{"Sink"}}
			request := ExecuteRequest{Request: Request{Rule: current}, Options: toolscontract.FlowQueryOptions{MaxDepth: 5}}
			wantPaths, wantNeighborhoods, wantCandidates, wantError := 1, 0, 1, false
			switch name {
			case "source", "incomplete_source":
				current.Sinks = nil
				wantPaths, wantNeighborhoods = 0, 1
			case "sink":
				current.Sources = nil
				wantPaths, wantNeighborhoods = 0, 1
			case "partial_query":
				source.queryError, wantError = failure, true
			case "no_sources", "no_sinks":
				wantPaths, wantCandidates = 0, 0
				source.resolve = nil
				if name == "no_sinks" {
					current.Sources = nil
					source.nodes = nil
				}
			case "foreign_expected":
				request.Options.ExpectedSnapshotIdentity = "foreign"
				wantPaths, wantCandidates, wantError = 0, 0, true
			case "preparation_error":
				source.resolve = func(toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
					return toolscontract.ResolveSymbolCandidatesResult{}, failure
				}
				wantPaths, wantCandidates, wantError = 0, 0, true
			}
			if name == "incomplete_pair" || name == "incomplete_source" {
				wantCandidates, wantPaths, wantNeighborhoods, wantError = 0, 0, 0, true
				source.resolve = func(toolscontract.ResolveSymbolCandidatesRequest) (toolscontract.ResolveSymbolCandidatesResult, error) {
					return toolscontract.ResolveSymbolCandidatesResult{ResolutionState: toolscontract.SymbolResolutionStateIncomplete, Truncated: true}, nil
				}
			}
			result, err := Execute(t.Context(), source, request)
			if source.paths != wantPaths || source.neighborhoods != wantNeighborhoods || len(result.Candidates.Items) != wantCandidates || (err != nil) != wantError || result.Candidates.Incomplete != wantError {
				t.Fatalf("calls=%d/%d candidates=%+v error=%v", source.paths, source.neighborhoods, result.Candidates, err)
			}
			if name == "partial_query" && !errors.Is(err, failure) {
				t.Fatalf("lost partial failure: %v", err)
			}
		})
	}
	if _, err := Execute(nil, nil, ExecuteRequest{}); err == nil {
		t.Fatal("nil composition was accepted")
	}
}
