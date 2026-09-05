package chainrender_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/chainrender"
	"github.com/winezer0/parser/basetypes"
)

type ChainRenderFormat = chainrender.ChainRenderFormat
type RenderOptions = chainrender.RenderOptions
type VulnerabilityChain = graphquery.VulnerabilityChain
type SourceSnippet = graphquery.SourceSnippet
type SourceLine = graphquery.SourceLine
type NodeSnapshot = graphquery.NodeSnapshot
type ChainHop = graphquery.ChainHop
type Path = graphquery.Path
type VulnerabilityEndpoint = graphquery.VulnerabilityEndpoint

const (
	RenderText     = chainrender.RenderText
	RenderMarkdown = chainrender.RenderMarkdown
	RenderJSON     = chainrender.RenderJSON
)

func TestRenderChainFormats(t *testing.T) {
	chain := renderTestChain()
	tests := []struct {
		name     string
		format   ChainRenderFormat
		contains []string
		validate func(*testing.T, string)
	}{
		{
			name: "text", format: RenderText,
			contains: []string{"Confidence: 0.900", "Source: app.Source (handler.go:3)", "calls @ handler.go:4", "Sink: app.Sink (handler.go:7)", "Sink()"},
		},
		{
			name: "markdown", format: RenderMarkdown,
			contains: []string{"## Vulnerability Chain", "`calls`", "~~~text", "Sink()", "### Source definition"},
		},
		{
			name: "json", format: RenderJSON,
			contains: []string{"\"qual_name\": \"app.Source\"", "\"call_site\"", "\"confidence\": 0.9"},
			validate: func(t *testing.T, output string) { require.True(t, json.Valid([]byte(output))) },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			output, err := chainrender.RenderChain(chain, test.format)
			require.NoError(t, err)
			for _, expected := range test.contains {
				require.Contains(t, output, expected)
			}
			if test.validate != nil {
				test.validate(t, output)
			}
		})
	}
}
func TestRenderChainSupportsMetadataOnlyAndMultipleChains(t *testing.T) {
	chain := renderTestChain()
	options := RenderOptions{IncludeSource: false, IncludeEdgeDetails: false}
	text, err := chainrender.RenderChain(chain, RenderText, options)
	require.NoError(t, err)
	require.Contains(t, text, "-[edge]->")
	require.NotContains(t, text, "Sink()")
	markdown, err := chainrender.RenderChains([]VulnerabilityChain{chain, chain}, RenderMarkdown, options)
	require.NoError(t, err)
	require.Equal(t, 2, countOccurrences(markdown, "## Vulnerability Chain"))
	require.NotContains(t, markdown, "~~~text")
	jsonOutput, err := chainrender.RenderChains([]VulnerabilityChain{chain}, RenderJSON)
	require.NoError(t, err)
	require.True(t, json.Valid([]byte(jsonOutput)))
}
func TestRenderChainRejectsUnknownFormat(t *testing.T) {
	_, err := chainrender.RenderChain(renderTestChain(), ChainRenderFormat("xml"))
	require.Error(t, err)
}
func renderTestChain() VulnerabilityChain {
	definitionSource := &SourceSnippet{
		Available: true, Lines: []SourceLine{{Number: 3, Text: "func Source() {"}, {Number: 4, Text: "\tSink()"}, {Number: 5, Text: "}"}},
	}
	callSite := &SourceSnippet{Available: true, Lines: []SourceLine{{Number: 4, Text: "\tSink()"}}}
	source := NodeSnapshot{ID: "source", Kind: basetypes.KindFunction, Name: "Source", QualName: "app.Source", FilePath: "handler.go", StartLine: 3, Resolved: true, Definition: definitionSource}
	sink := NodeSnapshot{ID: "sink", Kind: basetypes.KindFunction, Name: "Sink", QualName: "app.Sink", FilePath: "handler.go", StartLine: 7, Resolved: true}
	edge := &basetypes.Edge{From: source.ID, To: sink.ID, Kind: basetypes.EdgeCalls, SourceFile: "handler.go", Line: 4}
	return VulnerabilityChain{
		Path:   Path{Nodes: []string{source.ID, sink.ID}, Edges: []*basetypes.Edge{edge}, Confidence: 0.9},
		Source: VulnerabilityEndpoint{Node: source, Score: 0.9},
		Sink:   VulnerabilityEndpoint{Node: sink}, Confidence: 0.9,
		Hops: []ChainHop{{From: source, Edge: edge, To: sink, CallSite: callSite}},
	}
}
func countOccurrences(value, part string) int {
	count := 0
	for len(value) > 0 {
		index := indexOf(value, part)
		if index < 0 {
			break
		}
		count++
		value = value[index+len(part):]
	}
	return count
}
func indexOf(value, part string) int {
	for index := 0; index+len(part) <= len(value); index++ {
		if value[index:index+len(part)] == part {
			return index
		}
	}
	return -1
}
