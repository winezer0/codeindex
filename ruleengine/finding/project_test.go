package finding

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// projectionRule supplies a complete rule contract for detached evidence projection.
func projectionRule() *rule.Rule {
	return &rule.Rule{Name: "portable", Description: "guidance", Locate: rule.LocateNode, Mode: rule.ModeTF,
		ConfirmationKind: "data", Severity: rule.SeverityHigh, Category: rule.CategoryCommandInjection, Sources: []string{"source"}, Sinks: []string{"sink"}}
}

// projectionCandidate keeps native edge metadata, gaps and endpoint roles observable.
func projectionCandidate() pathmatch.Candidate {
	return pathmatch.Candidate{SourceIndex: 0, SinkIndex: 0, RootID: "root", Nodes: map[string]*toolscontract.NodeInfo{
		"source": {ID: "source", Name: "source", QualName: "app.source", Meta: map[string]any{"role": "source"}},
		"sink":   {ID: "sink", Name: "sink"},
	}, Path: toolscontract.GraphPath{Edges: []toolscontract.EdgeInfo{{From: "source", To: "sink", Kind: basetypes.EdgeCalls, Meta: map[string]any{"slot": "one"}}}},
		Gaps:       []toolscontract.Gap{{Code: "bounded", CandidateNodeIDs: []string{"candidate"}}},
		Annotation: pathmatch.Annotation{Confidence: .7, MinOrigin: "enriched", Gadgets: []string{"guard"}}}
}

// TestProjectNativeEvidence checks paired and one-sided results without any graph query.
func TestProjectNativeEvidence(t *testing.T) {
	for _, shape := range []string{"pair", "source", "sink", "root", "unknown", "sink_template"} {
		t.Run(shape, func(t *testing.T) {
			candidate := projectionCandidate()
			request := Projection{Rule: projectionRule(), Candidate: candidate,
				Source: Endpoint{Node: candidate.Nodes["source"]}, Sink: Endpoint{Node: candidate.Nodes["sink"]}}
			switch shape {
			case "source":
				request.Candidate.SinkIndex = -1
			case "sink":
				request.Candidate.SourceIndex = -1
			case "root":
				request.Candidate.SourceIndex = -1
				request.Candidate.Path.Edges = nil
			case "unknown":
				request.Source.Node = nil
				request.Sink.Node = nil
				request.Rule.Mode = rule.ModeCF
			case "sink_template":
				request.Sink.Template = &Finding{FilePath: "sink.go", Path: []PathHop{{}}}
			}
			result := Project(request)
			require.Equal(t, "portable", result.RuleName)
			require.Equal(t, "guidance", result.Description)
			require.Equal(t, "root", result.RootID)
			require.Equal(t, []string{"source"}, result.SourcePatterns)
			require.Equal(t, []toolscontract.Gap{{Code: "bounded", CandidateNodeIDs: []string{"candidate"}}}, result.GraphGaps)
			if shape == "pair" || shape == "sink_template" {
				require.Equal(t, "taint: source -> sink (1 hops)", result.Message)
				require.True(t, result.SourceProven)
			}
			if shape == "source" {
				require.Equal(t, "explore forward from app.source (1 hops)", result.Message)
				require.False(t, result.SourceProven)
			}
			if shape == "sink" {
				require.Equal(t, "explore backward from sink (1 hops)", result.Message)
			}
			if shape == "root" {
				require.Equal(t, "explore backward from sink (0 hops)", result.Message)
				require.Equal(t, toolscontract.FlowPathCandidate, result.EvidenceStatus)
			}
			if shape == "unknown" {
				require.Equal(t, " ->  (1 hops)", result.Message)
			}
			if shape == "sink_template" {
				require.Equal(t, "sink.go", result.FilePath)
				require.Len(t, result.Path, 1)
			}
			if len(result.Path) > 0 {
				result.Path[0].Edge.Meta["slot"] = "changed"
				require.Equal(t, "one", candidate.Path.Edges[0].Meta["slot"])
			}
			result.GraphGaps[0].CandidateNodeIDs[0] = "changed"
			require.Equal(t, "candidate", candidate.Gaps[0].CandidateNodeIDs[0])
		})
	}
}

// TestFromNodeIndexes retains independent contexts and safe absent endpoint fallbacks.
func TestFromNodeIndexes(t *testing.T) {
	candidate := projectionCandidate()
	execution := graphmatch.Execution{Candidates: pathmatch.Candidates{Items: []pathmatch.Candidate{candidate}}}
	require.Equal(t, "taint:  ->  (1 hops)", FromNode(projectionRule(), execution)[0].Message)
	execution.Prepared.Sources = []pathmatch.Endpoint{{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["source"]}}}
	execution.Prepared.Sinks = []pathmatch.Endpoint{{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["sink"]}}}
	require.Equal(t, "taint: source -> sink (1 hops)", FromNode(projectionRule(), execution)[0].Message)
	request := Projection{Rule: projectionRule(), Candidate: candidate, Source: Endpoint{Node: &toolscontract.NodeInfo{ID: "fallback", Name: "fallback"}}}
	require.Equal(t, "fallback", Project(request).Subject.Name)
}

// TestFromCodeOccurrences covers unprocessed, unbound, excluded and partially executed text.
func TestFromCodeOccurrences(t *testing.T) {
	for _, name := range []string{"unprocessed", "unbound", "anchored", "excluded", "missing_identity", "carrier", "pair", "failed", "represented"} {
		t.Run(name, func(t *testing.T) {
			current := projectionRule()
			current.Locate = rule.LocateCode
			match := codematch.Match{Role: rule.EndpointSink, Pattern: "sink", Text: textsearch.Match{FilePath: "main.go", StartLine: 3, EndLine: 3, StartColumn: 2, EndColumn: 6, MatchedText: "sink", ContextText: "sink()"}}
			binding := codeanchor.Binding{MatchedNodeID: "sink", TraversalNodeID: "sink", LocationSource: "exact", EvidenceStatus: "matched", Role: rule.EndpointSink, GapCodes: []string{"binding"}}
			occurrence := codegraph.Occurrence{Processed: true, Resolution: codeanchor.Resolution{Status: "matched", Candidates: []codeanchor.Candidate{{CallableNode: &toolscontract.NodeInfo{ID: "owner"}}}, GapCodes: []string{"binding", "range"}}, Bindings: []codeanchor.Binding{binding}}
			execution := codegraph.Execution{Prepared: codegraph.Prepared{Occurrences: []codegraph.Occurrence{occurrence}}}
			var cause error
			switch name {
			case "unprocessed":
				execution.Prepared.Occurrences = nil
			case "unbound":
				execution.Prepared.Occurrences[0].Bindings = nil
			case "excluded":
				execution.Prepared.Occurrences[0].ExcludedBindings = []int{0}
			case "missing_identity":
				execution.Prepared.Occurrences[0].Bindings[0].TraversalNodeID = ""
			case "carrier":
				execution.Prepared.Occurrences[0].Bindings[0].TraversalNodeID = ""
				execution.Prepared.Occurrences[0].Bindings[0].CarrierNodeID = "value"
			case "pair", "represented":
				candidate := projectionCandidate()
				execution.Prepared.Sources = []codegraph.Endpoint{{Endpoint: pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["source"]}}, MatchIndex: 0, BindingIndex: 0}}
				execution.Prepared.Sinks = []codegraph.Endpoint{{Endpoint: pathmatch.Endpoint{Endpoint: valueendpoint.Endpoint{Node: candidate.Nodes["sink"]}}, MatchIndex: 0, BindingIndex: 0}}
				execution.Flows = []codegraph.FlowExecution{{SourceIndex: 0, SinkIndex: 0, Pair: &pathmatch.PairResult{}, Candidates: pathmatch.Candidates{Items: []pathmatch.Candidate{candidate}}}}
				if name == "represented" {
					cause = errors.New("partial")
				}
			case "failed":
				cause = errors.New("partial")
				execution.Flows = []codegraph.FlowExecution{{SourceIndex: -1, SinkIndex: -1}}
			}
			findings := FromCode(current, []codematch.Match{match}, execution, cause)
			if name == "excluded" {
				require.Empty(t, findings)
				return
			}
			require.Len(t, findings, 1)
			require.Equal(t, "main.go", findings[0].FilePath)
			require.Equal(t, 3, findings[0].StartLine)
			if name == "failed" {
				require.Equal(t, QueryIncompleteCode, findings[0].GraphGaps[len(findings[0].GraphGaps)-1].Code)
			}
			if name == "pair" {
				require.Equal(t, "taint: source -> sink (1 hops)", findings[0].Message)
				require.Equal(t, []string{"owner"}, findings[0].CandidateNodeIDs)
			}
		})
	}
}

// TestFindingBoundaries verifies rune bounds, cloning and exact occurrence identities.
func TestFindingBoundaries(t *testing.T) {
	current := projectionRule()
	text := FromText(current, codematch.Match{Text: textsearch.Match{MatchedText: strings.Repeat("界", 101), ContextText: strings.Repeat("界", 201)}})
	require.Equal(t, strings.Repeat("界", 100)+"...", text.MatchedText)
	require.Equal(t, strings.Repeat("界", 200)+"...", text.ContextText)
	require.Equal(t, strings.Repeat("界", 201), text.SourceSnippets[0].Content)
	require.Nil(t, Clone(nil))
	require.True(t, SameTextOccurrence(nil, nil))
	require.False(t, SameTextOccurrence(text, nil))
	clone := Clone(text)
	clone.EndColumn++
	require.False(t, SameTextOccurrence(text, clone))
	candidate := projectionCandidate()
	projected := Project(Projection{Rule: current, Candidate: candidate, Source: Endpoint{Node: candidate.Nodes["source"]}})
	copy := Clone(projected)
	copy.Subject.Meta["role"] = "changed"
	copy.Path[0].Edge.Meta["slot"] = "changed"
	require.Equal(t, "source", projected.Subject.Meta["role"])
	require.Equal(t, "one", projected.Path[0].Edge.Meta["slot"])
	require.Equal(t, "", nodeDisplayName(nil))
	require.Empty(t, SemanticPathNodeIdentities(nil))
	require.Empty(t, SemanticPathIdentity(nil))
	require.Empty(t, SemanticPathEdgeKinds(nil))
	require.Equal(t, "", NodeIdentity(nil))
	require.Equal(t, "", NodeIdentity(&toolscontract.NodeInfo{}))
	require.Equal(t, "\x000\x000\x00id", NodeIdentity(&toolscontract.NodeInfo{ID: "id"}))
	require.Equal(t, []string{""}, SemanticPathEdgeKinds([]PathHop{{}}))
	require.Equal(t, []string{"\x000\x000\x00name"}, SemanticPathNodeIdentities([]PathHop{{From: &toolscontract.NodeInfo{Name: "name"}}}))
}
