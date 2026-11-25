package extractor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/pkg/pathsecurity"
)

const invalidLineRange = "extractor: invalid line range %d-%d"

// FileExtractor is a filesystem-based source code extractor.
// It reads file paths and line numbers independently of graph query tools.
type FileExtractor struct {
	root string // Source root directory
	opts ExtractOptions
}

// NewFileExtractor creates a filesystem extractor.
// root is the source root directory; the extractor can only read files under root.
func NewFileExtractor(root string, opts ExtractOptions) *FileExtractor {
	defaults := DefaultOptions()
	if opts.ContextLines <= 0 {
		opts.ContextLines = defaults.ContextLines
	}
	if opts.MaxLines <= 0 {
		opts.MaxLines = defaults.MaxLines
	}
	if root != "" {
		if absolute, err := filepath.Abs(root); err == nil {
			root = filepath.Clean(absolute)
			if resolved, resolveErr := pathsecurity.ResolveExisting(root); resolveErr == nil {
				root = resolved
			}
		}
	}
	return &FileExtractor{root: root, opts: opts}
}

// ExtractFunction extracts the complete source of a function.
func (f *FileExtractor) ExtractFunction(filePath string, startLine, endLine int) (string, error) {
	excerpt, err := f.readLines(filePath, startLine, endLine)
	return excerpt.Content, err
}

// ExtractContext extracts source code for a line range with surrounding context.
func (f *FileExtractor) ExtractContext(filePath string, startLine, endLine int, contextLines int) (SourceExcerpt, error) {
	if startLine < 1 || endLine < startLine {
		return SourceExcerpt{}, fmt.Errorf(invalidLineRange, startLine, endLine)
	}
	if contextLines <= 0 {
		contextLines = f.opts.ContextLines
	}
	fromLine := startLine - contextLines
	if fromLine < 1 {
		fromLine = 1
	}
	toLine := endLine + contextLines
	return f.readLines(filePath, fromLine, toLine)
}

// readLines reads a specified line range from a file.
func (f *FileExtractor) readLines(filePath string, fromLine, toLine int) (SourceExcerpt, error) {
	if fromLine < 1 || toLine < fromLine {
		return SourceExcerpt{}, fmt.Errorf(invalidLineRange, fromLine, toLine)
	}
	if toLine-fromLine+1 > f.opts.MaxLines {
		toLine = fromLine + f.opts.MaxLines - 1
	}
	fullPath, err := f.resolvePath(filePath)
	if err != nil {
		return SourceExcerpt{}, err
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return SourceExcerpt{}, fmt.Errorf("extractor: read %s: %w", fullPath, err)
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	// lines are 0-indexed, fromLine/toLine are 1-indexed
	startIdx := fromLine - 1
	if startIdx < 0 {
		startIdx = 0
	}
	endIdx := toLine
	if endIdx > len(lines) {
		endIdx = len(lines)
	}
	if startIdx >= len(lines) {
		return SourceExcerpt{}, fmt.Errorf("extractor: start line %d exceeds file length %d", fromLine, len(lines))
	}
	selected := lines[startIdx:endIdx]
	result := strings.Join(selected, "\n")
	if f.opts.TrimIndent {
		result = trimIndent(result)
	}
	return SourceExcerpt{StartLine: fromLine, EndLine: endIdx, Content: result}, nil
}

// resolvePath resolves a file path, prepending root if the path is relative.
func (f *FileExtractor) resolvePath(filePath string) (string, error) {
	if strings.TrimSpace(filePath) == "" {
		return "", fmt.Errorf("extractor: file path is required")
	}
	candidate := filePath
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(f.root, candidate)
	}
	if f.root == "" {
		absolute, err := pathsecurity.Absolute(candidate)
		if err != nil {
			return "", fmt.Errorf("extractor: resolve %s: %w", filePath, err)
		}
		return absolute, nil
	}
	_, resolved, err := pathsecurity.ResolveWithin(f.root, candidate)
	if err != nil {
		if strings.Contains(err.Error(), "escapes root") {
			return "", fmt.Errorf("extractor: path escapes source root: %s", filePath)
		}
		return "", fmt.Errorf("extractor: resolve symlinks %s: %w", candidate, err)
	}
	return resolved, nil
}

// trimIndent trims the common indentation prefix.
func trimIndent(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) == 0 {
		return s
	}
	minIndent := -1
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if len(trimmed) == 0 {
			continue
		}
		indent := len(line) - len(trimmed)
		if minIndent == -1 || indent < minIndent {
			minIndent = indent
		}
	}
	if minIndent <= 0 {
		return s
	}
	for i, line := range lines {
		if len(line) >= minIndent {
			lines[i] = line[minIndent:]
		}
	}
	return strings.Join(lines, "\n")
}
