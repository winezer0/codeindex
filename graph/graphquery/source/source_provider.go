package source

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	graphquery "github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// FileSourceOptions controls context and size limits for file-backed source reads.
type FileSourceOptions struct {
	ContextLines int
	MaxLines     int
}

// FileSourceProvider reads source spans below one configured root directory.
type FileSourceProvider struct {
	root         string
	contextLines int
	maxLines     int
}

// NewFileSourceProvider creates a source provider rooted at an existing directory.
func NewFileSourceProvider(root string, options ...FileSourceOptions) (*FileSourceProvider, error) {
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve source root: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("stat source root: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("source root is not a directory: %s", absolute)
	}
	configured := FileSourceOptions{MaxLines: 80}
	if len(options) > 0 {
		configured = options[0]
		if configured.MaxLines <= 0 {
			configured.MaxLines = 80
		}
		if configured.ContextLines < 0 {
			configured.ContextLines = 0
		}
	}
	return &FileSourceProvider{root: filepath.Clean(absolute), contextLines: configured.ContextLines, maxLines: configured.MaxLines}, nil
}

// ReadSpan reads an inclusive source span while enforcing root containment and line limits.
func (p *FileSourceProvider) ReadSpan(ctx context.Context, file graphquery.SourceFile, span graphquery.SourceSpan) (graphquery.SourceSnippet, error) {
	if ctx == nil {
		return graphquery.SourceSnippet{Span: span}, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return graphquery.SourceSnippet{Span: span}, err
	}
	if p == nil {
		return graphquery.SourceSnippet{Span: span}, fmt.Errorf("source provider is nil")
	}
	if span.StartLine <= 0 {
		return graphquery.SourceSnippet{Span: span}, fmt.Errorf("source start line must be positive")
	}
	path, err := p.resolvePath(file.Path, span.FilePath)
	if err != nil {
		return graphquery.SourceSnippet{Span: span}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return graphquery.SourceSnippet{Span: span}, fmt.Errorf("read source file: %w", err)
	}
	lines := splitSourceLines(string(data))
	start, end := sourceLineBounds(span, len(lines), p.contextLines)
	if start >= len(lines) || end < start {
		return graphquery.SourceSnippet{Span: span}, fmt.Errorf("source span is outside file: %s", path)
	}
	truncated := false
	if end-start+1 > p.maxLines {
		end = start + p.maxLines - 1
		truncated = true
	}
	result := graphquery.SourceSnippet{Span: span, Available: true, Truncated: truncated}
	result.Lines = make([]graphquery.SourceLine, 0, end-start+1)
	for index := start; index <= end; index++ {
		result.Lines = append(result.Lines, graphquery.SourceLine{Number: basetypes.SourceLineFromTreeSitterRow(uint32(index)), Text: lines[index]})
	}
	result.Text = sourceLinesText(result.Lines)
	return result, nil
}

// resolvePath selects a file path and enforces configured-root containment.
func (p *FileSourceProvider) resolvePath(primary, fallback string) (string, error) {
	path := primary
	if path == "" {
		path = fallback
	}
	if path == "" {
		return "", fmt.Errorf("source file path is empty")
	}
	candidate := path
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(p.root, candidate)
	}
	candidate, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve source file: %w", err)
	}
	if !withinDirectory(p.root, candidate) {
		return "", fmt.Errorf("source file is outside configured root: %s", path)
	}
	return p.rejectSymlinkEscape(candidate)
}

// rejectSymlinkEscape rejects existing symlinks that resolve outside the source root.
func (p *FileSourceProvider) rejectSymlinkEscape(candidate string) (string, error) {
	realRoot, rootErr := filepath.EvalSymlinks(p.root)
	realCandidate, candidateErr := filepath.EvalSymlinks(candidate)
	if rootErr == nil && candidateErr == nil && !withinDirectory(realRoot, realCandidate) {
		return "", fmt.Errorf("source symlink escapes configured root: %s", candidate)
	}
	return candidate, nil
}

// splitSourceLines normalizes line endings before source selection.
func splitSourceLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

// sourceLineBounds computes zero-based inclusive bounds with context lines.
func sourceLineBounds(span graphquery.SourceSpan, lineCount, contextLines int) (int, int) {
	start := span.StartLine - 1 - contextLines
	endLine := span.EndLine
	if endLine <= 0 {
		endLine = span.StartLine
	}
	end := endLine - 1 + contextLines
	if start < 0 {
		start = 0
	}
	if end >= lineCount {
		end = lineCount - 1
	}
	return start, end
}

// sourceLinesText joins numbered source lines into display text.
func sourceLinesText(lines []graphquery.SourceLine) string {
	values := make([]string, 0, len(lines))
	for _, line := range lines {
		values = append(values, line.Text)
	}
	return strings.Join(values, "\n")
}

// withinDirectory reports whether candidate is contained by root.
func withinDirectory(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)) && !filepath.IsAbs(relative)
}
