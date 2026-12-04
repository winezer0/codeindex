package textsearch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/contenthash"
)

var errSourceChanged = errors.New(IssueSourceChanged)

const (
	mapTextMatchStartPositionError = "map text match start position: %w"
	mapTextMatchEndPositionError   = "map text match end position: %w"
)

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

type searchableSource struct {
	content       []byte
	coordinates   *basetypes.SourceCoordinateMap
	removedCRLFAt []int
}

func (source searchableSource) sourceOffset(contentOffset int) int {
	return contentOffset + sort.SearchInts(source.removedCRLFAt, contentOffset)
}

func (source searchableSource) publicPosition(contentOffset int) (basetypes.LexicalPosition, error) {
	return source.coordinates.PublicPositionAtByteOffset(source.sourceOffset(contentOffset))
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
		digest := contenthash.FullHex(data)
		if digest != file.digest {
			return fileError(plan, file, applicable, index, errSourceChanged)
		}
	}
	source := searchableSource{content: data, coordinates: basetypes.NewSourceCoordinateMap(data)}
	if plan.Policy.NormalizeNewlines {
		source.content, source.removedCRLFAt = normalizeNewlines(data)
	}
	patternFiles := make(map[string]int, len(applicable))
	for _, pattern := range applicable {
		patternFiles[pattern.source.ID] = 1
	}
	result := fileResult{index: index, diagnostics: Diagnostics{ScannedFiles: 1, ScannedBytes: int64(len(data)), PatternChecks: int64(len(applicable)), PatternScannedFiles: patternFiles}}
	if plan.Mode == MatchLine {
		result.matches, result.err = matchLines(ctx, file.relative, source, applicable, plan.Budget.MaxMatchesPerFile+1)
	} else {
		var truncatedPatterns []string
		var fileTruncated bool
		result.matches, truncatedPatterns, fileTruncated, result.err = matchWholeFile(ctx, file.relative, source, applicable, plan.Budget)
		if result.err != nil {
			return result
		}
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
	if result.err != nil {
		return result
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
func matchLines(ctx context.Context, path string, source searchableSource, patterns []compiledPattern, limit int) ([]Match, error) {
	var matches []Match
	offset, line := 0, 0
	for _, rawLine := range bytes.Split(source.content, []byte{'\n'}) {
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
			startPosition, err := source.publicPosition(offset + indices[0])
			if err != nil {
				return matches, fmt.Errorf(mapTextMatchStartPositionError, err)
			}
			endPosition, err := source.publicPosition(offset + indices[1])
			if err != nil {
				return matches, fmt.Errorf(mapTextMatchEndPositionError, err)
			}
			matches = append(matches, Match{PatternID: pattern.source.ID, FilePath: path, StartByte: source.sourceOffset(offset + indices[0]), EndByte: source.sourceOffset(offset + indices[1]), StartLine: startPosition.Line, EndLine: endPosition.Line, StartColumn: startPosition.Column, EndColumn: endPosition.Column, MatchedText: content[indices[0]:indices[1]], LineText: content, ContextText: content})
		}
		offset += len(content) + 1
	}
	return matches, nil
}

// matchWholeFile returns every bounded match occurrence.
func matchWholeFile(ctx context.Context, path string, source searchableSource, patterns []compiledPattern, budget Budget) ([]Match, []string, bool, error) {
	var matches []Match
	var truncatedPatterns []string
	content := string(source.content)
	for _, pattern := range patterns {
		indices := pattern.re.FindAllStringIndex(content, budget.MaxMatchesPerPattern+1)
		if len(indices) > budget.MaxMatchesPerPattern {
			indices = indices[:budget.MaxMatchesPerPattern]
			truncatedPatterns = append(truncatedPatterns, pattern.source.ID)
		}
		for _, index := range indices {
			if ctx.Err() != nil {
				return matches, truncatedPatterns, false, nil
			}
			if len(matches) >= budget.MaxMatchesPerFile {
				return matches, truncatedPatterns, true, nil
			}
			startPosition, err := source.publicPosition(index[0])
			if err != nil {
				return matches, truncatedPatterns, false, fmt.Errorf(mapTextMatchStartPositionError, err)
			}
			endPosition, err := source.publicPosition(index[1])
			if err != nil {
				return matches, truncatedPatterns, false, fmt.Errorf(mapTextMatchEndPositionError, err)
			}
			matches = append(matches, Match{PatternID: pattern.source.ID, FilePath: path, StartByte: source.sourceOffset(index[0]), EndByte: source.sourceOffset(index[1]), StartLine: startPosition.Line, EndLine: endPosition.Line, StartColumn: startPosition.Column, EndColumn: endPosition.Column, MatchedText: content[index[0]:index[1]], ContextText: contextText(content, index[0], index[1])})
		}
	}
	return matches, truncatedPatterns, false, nil
}

func normalizeNewlines(source []byte) ([]byte, []int) {
	content := make([]byte, 0, len(source))
	var removedCRLFAt []int
	for offset := 0; offset < len(source); {
		if source[offset] == '\r' && offset+1 < len(source) && source[offset+1] == '\n' {
			removedCRLFAt = append(removedCRLFAt, len(content))
			content = append(content, '\n')
			offset += 2
			continue
		}
		content = append(content, source[offset])
		offset++
	}
	return content, removedCRLFAt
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
