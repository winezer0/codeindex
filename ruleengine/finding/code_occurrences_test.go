package finding

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
)

// TestCodeRepeatedSinkOccurrences preserves independent locations sharing the same graph identity.
func TestCodeRepeatedSinkOccurrences(t *testing.T) {
	current := projectionRule()
	current.Locate = rule.LocateCode
	matches := []codematch.Match{
		{Role: rule.EndpointSource, Pattern: "source", Text: textsearch.Match{FilePath: "main.go", StartLine: 2, MatchedText: "Source()"}},
		{Role: rule.EndpointSink, Pattern: "sink", Text: textsearch.Match{FilePath: "main.go", StartLine: 9, MatchedText: "Sink()"}},
		{Role: rule.EndpointSink, Pattern: "unknown", Text: textsearch.Match{FilePath: "main.go", StartLine: 12, MatchedText: "Unknown()"}},
		{Role: rule.EndpointSink, Pattern: "sink", Text: textsearch.Match{FilePath: "main.go", StartLine: 18, MatchedText: "SecondSink()"}},
	}
	candidate := projectionCandidate()
	sourceBinding := codeanchor.Binding{Role: rule.EndpointSource, MatchedNodeID: "source", TraversalNodeID: "source"}
	sinkBinding := codeanchor.Binding{Role: rule.EndpointSink, MatchedNodeID: "sink", TraversalNodeID: "sink"}
	execution := codegraph.Execution{Prepared: codegraph.Prepared{
		Occurrences: []codegraph.Occurrence{
			{Processed: true, Bindings: []codeanchor.Binding{sourceBinding}},
			{Processed: true, Bindings: []codeanchor.Binding{sinkBinding}},
			{Processed: true, Resolution: codeanchor.Resolution{Status: codeanchor.StatusCodeOnly}},
			{Processed: true, Bindings: []codeanchor.Binding{sinkBinding}},
		},
		Sources: []codegraph.Endpoint{{Endpoint: pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["source"]}}, MatchIndex: 0}},
		Sinks: []codegraph.Endpoint{
			{Endpoint: pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["sink"]}}, MatchIndex: 1},
			{Endpoint: pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["sink"]}}, MatchIndex: 3},
		},
	}, Flows: []codegraph.FlowExecution{
		{SourceIndex: 0, SinkIndex: 0, Pair: &pathmatch.PairResult{}, Candidates: pathmatch.Candidates{Items: []pathmatch.Candidate{candidate}}},
		{SourceIndex: 0, SinkIndex: 1, Pair: &pathmatch.PairResult{}, Candidates: pathmatch.Candidates{Items: []pathmatch.Candidate{candidate}}},
	}}
	actual := FromCode(current, matches, execution, nil)
	require.Len(t, actual, 3)
	require.Equal(t, []string{"Unknown()", "Sink()", "SecondSink()"}, []string{actual[0].MatchedText, actual[1].MatchedText, actual[2].MatchedText})
	require.Equal(t, []int{12, 9, 18}, []int{actual[0].StartLine, actual[1].StartLine, actual[2].StartLine})
	for _, finding := range actual[1:] {
		require.Equal(t, "source", finding.Subject.ID)
		require.Equal(t, "sink", finding.Target.ID)
		require.Equal(t, string(rule.EndpointSink), finding.AnchorRole)
		require.Equal(t, QueryShapePair, finding.QueryShape)
		require.True(t, finding.SourceProven)
	}
	actual[1].Path[0].Edge.Meta["slot"] = "changed"
	require.Equal(t, "one", actual[2].Path[0].Edge.Meta["slot"])
	require.Equal(t, "Sink()", matches[1].Text.MatchedText)
}
