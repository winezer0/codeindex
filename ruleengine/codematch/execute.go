// Package codematch executes portable CODE rules in one bounded source scan.
package codematch

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

const contextRequired = "codematch: context is required"

// Request selects rules, source inputs, and shared search limits.
// Frozen distinguishes an empty caller inventory from repository discovery.
type Request struct {
	Root   string
	Rules  []*rule.Rule
	Files  []plan.PlannedFile
	Frozen bool
	Budget textsearch.Budget
}

// Match retains the exact text evidence and its rule endpoint identity.
type Match struct {
	Text    textsearch.Match
	Pattern string
	Role    rule.EndpointRole
}

// Result contains matches, failures, and accounting aligned with Request.Rules.
type Result struct {
	Matches      [][]Match
	Errors       []error
	ScannedFiles []int
	Diagnostics  textsearch.Diagnostics
}

// Execute compiles all rules before scanning each selected source file once.
// Invalid rules fail independently; partial matches retain incomplete diagnostics.
func Execute(ctx context.Context, request Request) Result {
	result := Result{
		Matches: make([][]Match, len(request.Rules)), Errors: make([]error, len(request.Rules)),
		ScannedFiles: make([]int, len(request.Rules)),
	}
	if ctx == nil {
		setUnsetErrors(&result, errors.New(contextRequired))
		return result
	}
	if err := ctx.Err(); err != nil {
		setUnsetErrors(&result, err)
		return result
	}
	patterns, owners := compileRules(request.Rules, &result)
	if len(patterns) == 0 || (request.Frozen && len(request.Files) == 0) {
		return result
	}
	sources := make([]textsearch.SourceFile, 0, len(request.Files))
	for _, file := range request.Files {
		sources = append(sources, textsearch.SourceFile{Path: file.Path, Digest: file.ContentDigest})
	}
	searcher, err := textsearch.New(textsearch.Options{})
	if err != nil {
		setUnsetErrors(&result, err)
		return result
	}
	budget := searchBudget(request.Budget, len(patterns))
	if request.Frozen && budget.MaxFiles > len(sources) {
		budget.MaxFiles = len(sources)
	}
	searched, err := searcher.Execute(ctx, textsearch.Plan{
		Root: request.Root, Patterns: patterns, Files: sources, Budget: budget,
		Policy: textsearch.FilePolicy{SkipSymlinks: true, SkipBinary: true, NormalizeNewlines: true},
		Mode:   textsearch.MatchWholeFile, Emission: textsearch.EmitPerOccurrence, Errors: textsearch.ErrorPartial,
	})
	if err != nil {
		setUnsetErrors(&result, err)
		return result
	}
	result.Diagnostics = searched.Diagnostics
	for id, count := range searched.Diagnostics.PatternScannedFiles {
		owner, exists := owners[id]
		if exists && count > result.ScannedFiles[owner.ruleIndex] {
			result.ScannedFiles[owner.ruleIndex] = count
		}
	}
	for _, match := range searched.Matches {
		owner := owners[match.PatternID]
		result.Matches[owner.ruleIndex] = append(result.Matches[owner.ruleIndex], Match{
			Text: match, Pattern: owner.expression, Role: owner.role,
		})
	}
	assignIssues(&result, searched.Diagnostics, owners)
	return result
}

// setUnsetErrors records a shared failure without replacing earlier rule errors.
func setUnsetErrors(result *Result, err error) {
	for index := range result.Errors {
		if result.Errors[index] == nil {
			result.Errors[index] = err
		}
	}
}
