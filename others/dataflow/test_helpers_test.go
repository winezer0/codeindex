package dataflow

import (
	"context"
	"testing"
)

func mustFindPaths(t *testing.T, e *Engine, q Query) QueryResult {
	t.Helper()
	result, err := e.FindPathsContext(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func mustFlow(t *testing.T, e *Engine, sourceID, sinkID string, maxDepth, maxPaths int) []Path {
	t.Helper()
	paths, err := e.FlowBetweenContext(context.Background(), sourceID, sinkID, maxDepth, maxPaths)
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func mustTaint(t *testing.T, e *Engine, sourcePattern, sinkPattern TaintPattern, maxDepth, limit int) []TaintFinding {
	t.Helper()
	findings, err := e.TaintPathsContext(context.Background(), sourcePattern, sinkPattern, maxDepth, limit)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}
