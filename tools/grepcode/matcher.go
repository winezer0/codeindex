package grepcode

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/pkg/textsearch"
)

var skippedDirectories = []string{".git", "node_modules", "vendor", ".codegraph"}

// Search performs bounded raw repository text search through TextSearchEngine.
func (s *Searcher) Search(ctx context.Context, req Request) (Result, error) {
	if strings.TrimSpace(req.Pattern) == "" {
		return Result{}, ErrEmptyPattern
	}
	maxResults := req.MaxResults
	if maxResults <= 0 || maxResults > s.maxResults {
		maxResults = s.maxResults
	}
	engine, err := textsearch.New(textsearch.Options{})
	if err != nil {
		return Result{}, err
	}
	result, err := engine.Execute(ctx, textsearch.Plan{
		Root: s.root, Path: req.Path,
		Patterns: []textsearch.Pattern{{
			ID: "grep", Expression: req.Pattern, CaseInsensitive: req.CaseInsensitive,
			AllowedFiles: req.AllowedPaths,
		}},
		Policy: textsearch.FilePolicy{
			Glob: req.Glob, ExcludedDirs: skippedDirectories,
			SkipSymlinks: true, SkipBinary: true,
		},
		Budget: textsearch.Budget{
			MaxFileBytes: s.maxFileBytes, MaxFiles: s.maxFiles,
			MaxMatches: maxResults, MaxMatchesPerFile: maxResults,
			MaxMatchesPerPattern: maxResults,
		},
		Mode: textsearch.MatchLine, Emission: textsearch.EmitPerLine,
		Errors: textsearch.ErrorStrict,
	})
	if err != nil {
		if strings.Contains(err.Error(), "path outside root") {
			return Result{}, errorsPathTraversal(req.Path)
		}
		return Result{}, err
	}
	out := Result{Truncated: result.Diagnostics.Truncated, Matches: make([]Match, 0, len(result.Matches))}
	for _, match := range result.Matches {
		out.Matches = append(out.Matches, Match{FilePath: match.FilePath, Line: match.StartLine, Content: match.LineText})
	}
	return out, nil
}
