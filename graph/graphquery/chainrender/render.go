package chainrender

import (
	"encoding/json"
	"fmt"
	"strings"

	graphquery "github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

type chain = graphquery.VulnerabilityChain
type chainHop = graphquery.ChainHop
type nodeSnapshot = graphquery.NodeSnapshot
type sourceSnippet = graphquery.SourceSnippet

// ChainRenderFormat selects a human-readable or machine-readable chain format.
type ChainRenderFormat string

const (
	// RenderText renders a compact plain-text chain.
	RenderText ChainRenderFormat = "text"
	// RenderMarkdown renders a Markdown chain with source code blocks.
	RenderMarkdown ChainRenderFormat = "markdown"
	// RenderJSON renders the complete hydrated chain as JSON.
	RenderJSON ChainRenderFormat = "json"
)

// RenderOptions controls source and edge details in human-readable output.
type RenderOptions struct {
	IncludeSource      bool
	IncludeEdgeDetails bool
}

// RenderChain renders one hydrated vulnerability chain.
func RenderChain(chain graphquery.VulnerabilityChain, format ChainRenderFormat, options ...RenderOptions) (string, error) {
	configured := renderOptions(options)
	switch format {
	case RenderText:
		return renderTextChain(chain, configured), nil
	case RenderMarkdown:
		return renderMarkdownChain(chain, configured), nil
	case RenderJSON:
		data, err := json.MarshalIndent(chain, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshal vulnerability chain: %w", err)
		}
		return string(data), nil
	default:
		return "", fmt.Errorf("unsupported chain render format: %s", format)
	}
}

// RenderChains renders multiple hydrated vulnerability chains.
func RenderChains(chains []graphquery.VulnerabilityChain, format ChainRenderFormat, options ...RenderOptions) (string, error) {
	configured := renderOptions(options)
	if !supportedRenderFormat(format) {
		return "", fmt.Errorf("unsupported chain render format: %s", format)
	}
	if format == RenderJSON {
		data, err := json.MarshalIndent(chains, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshal vulnerability chains: %w", err)
		}
		return string(data), nil
	}
	parts := make([]string, 0, len(chains))
	for _, chain := range chains {
		part, err := RenderChain(chain, format, configured)
		if err != nil {
			return "", err
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "\n\n"), nil
}

// renderOptions applies source-rich defaults when options are omitted.
func renderOptions(options []RenderOptions) RenderOptions {
	if len(options) == 0 {
		return RenderOptions{IncludeSource: true, IncludeEdgeDetails: true}
	}
	return options[0]
}

// renderTextChain renders one chain as plain text.
func renderTextChain(chain chain, options RenderOptions) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "Confidence: %.3f\n", chain.Confidence)
	fmt.Fprintf(&builder, "Source: %s\n", endpointDisplay(chain.Source))
	if options.IncludeSource {
		writeTextSnippet(&builder, chain.Source.Node.Definition, "  ")
	}
	for _, hop := range chain.Hops {
		builder.WriteString(formatHopText(hop, options.IncludeEdgeDetails))
		if options.IncludeSource {
			writeTextSnippet(&builder, hop.CallSite, "  ")
		}
	}
	fmt.Fprintf(&builder, "Sink: %s\n", endpointDisplay(chain.Sink))
	if options.IncludeSource {
		writeTextSnippet(&builder, chain.Sink.Node.Definition, "  ")
	}
	return strings.TrimRight(builder.String(), "\n")
}

// renderMarkdownChain renders one chain as Markdown.
func renderMarkdownChain(chain chain, options RenderOptions) string {
	var builder strings.Builder
	builder.WriteString("## Vulnerability Chain\n\n")
	fmt.Fprintf(&builder, "- Confidence: `%.3f`\n", chain.Confidence)
	fmt.Fprintf(&builder, "- Source: `%s`\n", markdownInline(endpointDisplay(chain.Source)))
	fmt.Fprintf(&builder, "- Sink: `%s`\n\n", markdownInline(endpointDisplay(chain.Sink)))
	for index, hop := range chain.Hops {
		fmt.Fprintf(&builder, "%d. `%s` --`%s`--> `%s`", index+1, markdownInline(nodeDisplay(hop.From)), edgeDisplay(hop.Edge), markdownInline(nodeDisplay(hop.To)))
		if options.IncludeEdgeDetails && hop.Edge != nil && hop.Edge.SourceFile != "" {
			fmt.Fprintf(&builder, " (`%s:%d`)", markdownInline(hop.Edge.SourceFile), hop.Edge.Line)
		}
		builder.WriteString("\n")
		if options.IncludeSource {
			writeMarkdownSnippet(&builder, hop.CallSite)
		}
	}
	if options.IncludeSource {
		writeMarkdownDefinition(&builder, "Source definition", chain.Source.Node.Definition)
		writeMarkdownDefinition(&builder, "Sink definition", chain.Sink.Node.Definition)
	}
	return strings.TrimRight(builder.String(), "\n")
}

// formatHopText formats one chain hop for plain-text output.
func formatHopText(hop chainHop, includeDetails bool) string {
	label := "edge"
	if includeDetails {
		label = edgeDisplay(hop.Edge)
	}
	location := ""
	if includeDetails && hop.Edge != nil && hop.Edge.SourceFile != "" {
		location = fmt.Sprintf(" @ %s:%d", hop.Edge.SourceFile, hop.Edge.Line)
	}
	return fmt.Sprintf("%s -[%s%s]-> %s\n", nodeDisplay(hop.From), label, location, nodeDisplay(hop.To))
}

// writeTextSnippet appends numbered source lines to plain-text output.
func writeTextSnippet(builder *strings.Builder, snippet *sourceSnippet, prefix string) {
	if snippet == nil {
		return
	}
	if !snippet.Available {
		if snippet.Error != "" {
			fmt.Fprintf(builder, "%s[source unavailable: %s]\n", prefix, snippet.Error)
		}
		return
	}
	for _, line := range snippet.Lines {
		fmt.Fprintf(builder, "%s%d | %s\n", prefix, line.Number, line.Text)
	}
}

// writeMarkdownSnippet appends a fenced Markdown source block.
func writeMarkdownSnippet(builder *strings.Builder, snippet *sourceSnippet) {
	if snippet == nil {
		return
	}
	if !snippet.Available {
		if snippet.Error != "" {
			fmt.Fprintf(builder, "   > source unavailable: %s\n", markdownInline(snippet.Error))
		}
		return
	}
	builder.WriteString("\n   ~~~text\n")
	for _, line := range snippet.Lines {
		fmt.Fprintf(builder, "   %d | %s\n", line.Number, strings.ReplaceAll(line.Text, "~~~", "~ ~ ~"))
	}
	builder.WriteString("   ~~~\n")
}

// writeMarkdownDefinition appends one named definition block.
func writeMarkdownDefinition(builder *strings.Builder, title string, snippet *sourceSnippet) {
	if snippet == nil {
		return
	}
	fmt.Fprintf(builder, "\n### %s\n", title)
	writeMarkdownSnippet(builder, snippet)
}

// endpointDisplay formats an endpoint and its candidate score.
func endpointDisplay(endpoint graphquery.VulnerabilityEndpoint) string {
	label := nodeDisplay(endpoint.Node)
	if endpoint.Score > 0 {
		return fmt.Sprintf("%s [score=%.3f]", label, endpoint.Score)
	}
	return label
}

// nodeDisplay formats a node name and definition position.
func nodeDisplay(node nodeSnapshot) string {
	name := node.QualName
	if name == "" && node.TypeName != "" && node.Method != "" {
		name = node.TypeName + "." + node.Method
	}
	if name == "" {
		name = node.Name
	}
	if name == "" {
		name = node.ID
	}
	if node.FilePath != "" && node.StartLine > 0 {
		return fmt.Sprintf("%s (%s:%d)", name, node.FilePath, node.StartLine)
	}
	return name
}

// edgeDisplay formats an edge kind for chain output.
func edgeDisplay(edge *basetypes.Edge) string {
	if edge == nil {
		return "edge"
	}
	return string(edge.Kind)
}

// markdownInline escapes values used inside Markdown code spans.
func markdownInline(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "`", "'"), "\n", " ")
}

// supportedRenderFormat validates the public renderer format set.
func supportedRenderFormat(format ChainRenderFormat) bool {
	return format == RenderText || format == RenderMarkdown || format == RenderJSON
}
