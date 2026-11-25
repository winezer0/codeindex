// Package extractor provides source code extraction.
//
// It reads source snippets from the local filesystem for attaching context in Findings.
// Line numbers are provided by graph nodes (GraphNode.StartLine/EndLine),
// extractor only reads files by line range.
package extractor

// Extractor is the source code extractor interface.
type Extractor interface {
	// ExtractFunction extracts the complete source of a function (from startLine to endLine).
	ExtractFunction(filePath string, startLine, endLine int) (string, error)

	// ExtractContext extracts source code for a line range with surrounding context.
	ExtractContext(filePath string, startLine, endLine int, contextLines int) (SourceExcerpt, error)
}

// ExtractOptions holds source extraction configuration.
type ExtractOptions struct {
	ContextLines int  // Number of context lines (default 5)
	MaxLines     int  // Max lines per snippet (default 200)
	TrimIndent   bool // Whether to trim common indentation (default false)
}

// DefaultOptions returns the default extraction options.
func DefaultOptions() ExtractOptions {
	return ExtractOptions{
		ContextLines: 5,
		MaxLines:     200,
		TrimIndent:   false,
	}
}

// SourceExcerpt carries the actual inclusive source range after context expansion and limits.
type SourceExcerpt struct {
	StartLine int
	EndLine   int
	Content   string
}
