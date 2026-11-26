package textsearch

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/winezer0/parser/contenthash"
)

var errSourceChanged = errors.New(IssueSourceChanged)

type fileResult struct {
	index       int
	matches     []Match
	diagnostics Diagnostics
	err         error
}

type patternRouter struct {
	universal []compiledPattern
	bySuffix  map[string][]compiledPattern
}

// scanFiles scans concurrently and streams matches in deterministic file/offset/pattern order.
func scanFiles(ctx context.Context, plan Plan, patterns []compiledPattern, files []sourceFile, sink MatchSink) (Diagnostics, error) {
	if len(files) == 0 {
		return Diagnostics{}, nil
	}
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	workers := min(plan.Budget.Workers, len(files))
	router := newPatternRouter(patterns)
	jobs := make(chan int, plan.Budget.QueueSize)
	results := make(chan fileResult, workers)
	var group sync.WaitGroup
	for range workers {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range jobs {
				result := scanFile(workerCtx, plan, router, files[index], index)
				select {
				case results <- result:
				case <-workerCtx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for index := range files {
			select {
			case jobs <- index:
			case <-workerCtx.Done():
				return
			}
		}
	}()
	go func() { group.Wait(); close(results) }()
	pending := make(map[int]fileResult, workers)
	next := 0
	matchCount := 0
	diagnostics := Diagnostics{}
	var terminalErr error
	stopped := false
	for result := range results {
		pending[result.index] = result
		for {
			current, ok := pending[next]
			if !ok {
				break
			}
			delete(pending, next)
			next++
			if stopped {
				continue
			}
			diagnostics = mergeDiagnostics(diagnostics, current.diagnostics)
			if current.err != nil {
				terminalErr, stopped = current.err, true
				cancel()
				continue
			}
			sort.SliceStable(current.matches, func(i, j int) bool {
				if current.matches[i].StartByte != current.matches[j].StartByte {
					return current.matches[i].StartByte < current.matches[j].StartByte
				}
				return current.matches[i].PatternID < current.matches[j].PatternID
			})
			for _, match := range current.matches {
				if matchCount >= plan.Budget.MaxMatches {
					diagnostics.Truncated = true
					diagnostics.Reasons = append(diagnostics.Reasons, ReasonMaxMatches)
					stopped = true
					cancel()
					break
				}
				if err := sink.Accept(ctx, match); err != nil {
					terminalErr, stopped = err, true
					cancel()
					break
				}
				matchCount++
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return diagnostics, err
	}
	return diagnostics, terminalErr
}

// scanFile reads and matches one source file.
func scanFile(ctx context.Context, plan Plan, router patternRouter, file sourceFile, index int) fileResult {
	applicable := router.applicable(file.relative)
	if len(applicable) == 0 {
		return fileResult{index: index, diagnostics: Diagnostics{SkippedFiles: 1}}
	}
	readLimit := plan.Budget.MaxFileBytes
	if plan.Budget.MaxTotalBytes > 0 && file.sizeKnown && file.size < readLimit {
		readLimit = file.size
	}
	data, err := readBounded(file.absolute, readLimit)
	if err != nil {
		return fileError(plan, file, applicable, index, err)
	}
	if plan.Policy.SkipBinary && bytes.IndexByte(data[:min(len(data), 4096)], 0) >= 0 {
		return fileResult{index: index, diagnostics: Diagnostics{SkippedFiles: 1}}
	}
	if file.digest != "" {
		digest := contenthash.Sum256(data)
		if hex.EncodeToString(digest[:]) != file.digest {
			return fileError(plan, file, applicable, index, errSourceChanged)
		}
	}
	if plan.Policy.NormalizeNewlines {
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	}
	patternFiles := make(map[string]int, len(applicable))
	for _, pattern := range applicable {
		patternFiles[pattern.source.ID] = 1
	}
	result := fileResult{index: index, diagnostics: Diagnostics{ScannedFiles: 1, ScannedBytes: int64(len(data)), PatternChecks: int64(len(applicable)), PatternScannedFiles: patternFiles}}
	if plan.Mode == MatchLine {
		result.matches = matchLines(ctx, file.relative, data, applicable, plan.Budget.MaxMatchesPerFile+1)
	} else {
		var truncatedPatterns []string
		var fileTruncated bool
		result.matches, truncatedPatterns, fileTruncated = matchWholeFile(ctx, file.relative, data, applicable, plan.Budget)
		if len(truncatedPatterns) > 0 {
			result.diagnostics.Truncated = true
			result.diagnostics.Reasons = append(result.diagnostics.Reasons, ReasonMaxMatchesPerPattern)
			result.diagnostics.Issues = append(result.diagnostics.Issues, Issue{Code: IssueMatchLimit, FilePath: file.relative, PatternIDs: truncatedPatterns, Reason: "matches exceed per-pattern limit"})
		}
		if fileTruncated {
			result.diagnostics.Truncated = true
			result.diagnostics.Reasons = append(result.diagnostics.Reasons, ReasonMaxMatchesPerFile)
			result.diagnostics.Issues = append(result.diagnostics.Issues, Issue{Code: IssueMatchLimit, FilePath: file.relative, PatternIDs: patternIDs(applicable), Reason: "matches exceed per-file limit"})
		}
	}
	if len(result.matches) > plan.Budget.MaxMatchesPerFile {
		result.matches = result.matches[:plan.Budget.MaxMatchesPerFile]
		result.diagnostics.Truncated = true
		result.diagnostics.Reasons = append(result.diagnostics.Reasons, ReasonMaxMatchesPerFile)
		result.diagnostics.Issues = append(result.diagnostics.Issues, Issue{Code: IssueMatchLimit, FilePath: file.relative, PatternIDs: patternIDs(applicable), Reason: "matches exceed per-file limit"})
	}
	return result
}

func readBounded(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file exceeds size limit")
	}
	return data, nil
}

// fileError applies strict or partial file error semantics.
func fileError(plan Plan, file sourceFile, patterns []compiledPattern, index int, err error) fileResult {
	if plan.Errors == ErrorStrict {
		return fileResult{index: index, err: err}
	}
	ids := make([]string, len(patterns))
	for i, pattern := range patterns {
		ids[i] = pattern.source.ID
	}
	code := IssueReadFailed
	if errors.Is(err, errSourceChanged) {
		code = IssueSourceChanged
	}
	return fileResult{index: index, diagnostics: Diagnostics{FailedFiles: 1, Issues: []Issue{{Code: code, FilePath: file.relative, PatternIDs: ids, Reason: err.Error()}}}}
}

// applicablePatterns selects patterns by extension and allowed path.
func newPatternRouter(patterns []compiledPattern) patternRouter {
	router := patternRouter{bySuffix: make(map[string][]compiledPattern)}
	for _, pattern := range patterns {
		if len(pattern.source.Extensions) == 0 {
			router.universal = append(router.universal, pattern)
			continue
		}
		seen := make(map[string]struct{}, len(pattern.source.Extensions))
		for _, extension := range pattern.source.Extensions {
			suffix := strings.ToLower(extension)
			if _, exists := seen[suffix]; exists {
				continue
			}
			seen[suffix] = struct{}{}
			router.bySuffix[suffix] = append(router.bySuffix[suffix], pattern)
		}
	}
	return router
}

func (router patternRouter) applicable(path string) []compiledPattern {
	lower := strings.ToLower(path)
	selected := make(map[string]compiledPattern, len(router.universal))
	for _, pattern := range router.universal {
		selected[pattern.source.ID] = pattern
	}
	for suffix, patterns := range router.bySuffix {
		if !strings.HasSuffix(lower, suffix) {
			continue
		}
		for _, pattern := range patterns {
			selected[pattern.source.ID] = pattern
		}
	}
	result := make([]compiledPattern, 0, len(selected))
	for _, pattern := range selected {
		if matchesAllowedPath(path, pattern.source.AllowedFiles, pattern.source.AllowedPrefixes) {
			result = append(result, pattern)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].source.ID < result[j].source.ID })
	return result
}

// matchesAllowedPath reports whether a path is inside an allowed prefix.
func matchesAllowedPath(path string, files, prefixes []string) bool {
	if len(files) == 0 && len(prefixes) == 0 {
		return true
	}
	for _, file := range files {
		if path == normalizeSearchPath(file) {
			return true
		}
	}
	for _, prefix := range prefixes {
		clean := normalizeSearchPath(prefix)
		if path == clean || strings.HasPrefix(path, clean+"/") {
			return true
		}
	}
	return false
}

func normalizeSearchPath(value string) string {
	return strings.Trim(filepath.ToSlash(filepath.Clean(value)), "/")
}

// matchLines returns at most one match per line and pattern.
func matchLines(ctx context.Context, path string, data []byte, patterns []compiledPattern, limit int) []Match {
	var matches []Match
	offset, line := 0, 0
	for _, rawLine := range bytes.Split(data, []byte{'\n'}) {
		if ctx.Err() != nil || len(matches) >= limit {
			break
		}
		line++
		content := string(rawLine)
		for _, pattern := range patterns {
			indices := pattern.re.FindStringIndex(content)
			if indices == nil {
				continue
			}
			matches = append(matches, Match{PatternID: pattern.source.ID, FilePath: path, StartByte: offset + indices[0], EndByte: offset + indices[1], StartLine: line, EndLine: line, StartColumn: utf8.RuneCountInString(content[:indices[0]]) + 1, EndColumn: utf8.RuneCountInString(content[:indices[1]]) + 1, MatchedText: content[indices[0]:indices[1]], LineText: content, ContextText: content})
		}
		offset += len(content) + 1
	}
	return matches
}

// matchWholeFile returns every bounded match occurrence.
func matchWholeFile(ctx context.Context, path string, data []byte, patterns []compiledPattern, budget Budget) ([]Match, []string, bool) {
	var matches []Match
	var truncatedPatterns []string
	content := string(data)
	for _, pattern := range patterns {
		indices := pattern.re.FindAllStringIndex(content, budget.MaxMatchesPerPattern+1)
		if len(indices) > budget.MaxMatchesPerPattern {
			indices = indices[:budget.MaxMatchesPerPattern]
			truncatedPatterns = append(truncatedPatterns, pattern.source.ID)
		}
		for _, index := range indices {
			if ctx.Err() != nil {
				return matches, truncatedPatterns, false
			}
			if len(matches) >= budget.MaxMatchesPerFile {
				return matches, truncatedPatterns, true
			}
			startLine, startColumn := lineColumn(data, index[0])
			endLine, endColumn := lineColumn(data, index[1])
			matches = append(matches, Match{PatternID: pattern.source.ID, FilePath: path, StartByte: index[0], EndByte: index[1], StartLine: startLine, EndLine: endLine, StartColumn: startColumn, EndColumn: endColumn, MatchedText: content[index[0]:index[1]], ContextText: contextText(content, index[0], index[1])})
		}
	}
	return matches, truncatedPatterns, false
}

// lineColumn converts a byte offset to one-based line and column values.
func lineColumn(data []byte, offset int) (int, int) {
	line := bytes.Count(data[:min(offset, len(data))], []byte{'\n'}) + 1
	bounded := min(offset, len(data))
	last := bytes.LastIndexByte(data[:bounded], '\n')
	return line, utf8.RuneCount(data[last+1:bounded]) + 1
}

// contextText returns the complete matched line range.
func contextText(content string, start, end int) string {
	lineStart := strings.LastIndex(content[:start], "\n") + 1
	lineEnd := strings.Index(content[end:], "\n")
	if lineEnd < 0 {
		lineEnd = len(content)
	} else {
		lineEnd += end
	}
	return content[lineStart:lineEnd]
}

// String formats a match for diagnostic use.
func (m Match) String() string {
	return fmt.Sprintf("%s:%d:%d", m.FilePath, m.StartLine, m.StartColumn)
}
