package textsearch

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const (
	defaultMaxFileBytes     = int64(4 << 20)
	defaultMaxFiles         = 10000
	defaultMaxMatches       = 200
	defaultMaxPatternChecks = int64(1_000_000)
	defaultWorkers          = 4
	defaultQueueSize        = 16
)

// Engine executes bounded text-search plans.
type Engine struct{ options Options }

type compiledPattern struct {
	source Pattern
	re     *regexp.Regexp
}

// New creates a text-search engine.
func New(options Options) (*Engine, error) {
	budget := options.Budget
	if budget.MaxFileBytes < 0 || budget.MaxFiles < 0 || budget.MaxTotalBytes < 0 || budget.MaxMatches < 0 || budget.MaxMatchesPerFile < 0 || budget.MaxMatchesPerPattern < 0 || budget.MaxPatternChecks < 0 || budget.Workers < 0 || budget.QueueSize < 0 {
		return nil, errors.New("textsearch: invalid default budget")
	}
	return &Engine{options: options}, nil
}

// Execute collects all ordered matches within the plan budget.
func (e *Engine) Execute(ctx context.Context, plan Plan) (Result, error) {
	collector := &collectSink{}
	diagnostics, err := e.ExecuteTo(ctx, plan, collector)
	return Result{Matches: collector.matches, Diagnostics: diagnostics}, err
}

// ExecuteTo executes a plan and emits deterministic ordered matches.
func (e *Engine) ExecuteTo(ctx context.Context, plan Plan, sink MatchSink) (Diagnostics, error) {
	if ctx == nil || sink == nil {
		return Diagnostics{}, errors.New("textsearch: context and sink are required")
	}
	patterns, normalized, err := e.normalize(plan)
	if err != nil {
		return Diagnostics{}, err
	}
	files, diagnostics, err := discoverFiles(ctx, normalized, patterns)
	if err != nil {
		return diagnostics, err
	}
	scanDiagnostics, err := scanFiles(ctx, normalized, patterns, files, sink)
	diagnostics = mergeDiagnostics(diagnostics, scanDiagnostics)
	if err != nil {
		return diagnostics, err
	}
	return diagnostics, nil
}

// normalize validates a plan and applies engine defaults.
func (e *Engine) normalize(plan Plan) ([]compiledPattern, Plan, error) {
	if strings.TrimSpace(plan.Root) == "" || len(plan.Patterns) == 0 {
		return nil, plan, errors.New("textsearch: root and patterns are required")
	}
	if plan.Mode == "" {
		plan.Mode = MatchLine
	}
	if plan.Emission == "" {
		plan.Emission = EmitPerLine
	}
	if (plan.Mode != MatchLine || plan.Emission != EmitPerLine) && (plan.Mode != MatchWholeFile || plan.Emission != EmitPerOccurrence) {
		return nil, plan, fmt.Errorf("textsearch: unsupported mode and emission combination %q/%q", plan.Mode, plan.Emission)
	}
	if plan.Errors == "" {
		plan.Errors = ErrorStrict
	}
	plan.Budget = normalizedBudget(plan.Budget, e.options.Budget)
	seen := make(map[string]struct{}, len(plan.Patterns))
	compiled := make([]compiledPattern, 0, len(plan.Patterns))
	for _, pattern := range plan.Patterns {
		if pattern.ID == "" || pattern.Expression == "" {
			return nil, plan, errors.New("textsearch: pattern id and expression are required")
		}
		if _, ok := seen[pattern.ID]; ok {
			return nil, plan, fmt.Errorf("textsearch: duplicate pattern id %q", pattern.ID)
		}
		seen[pattern.ID] = struct{}{}
		expression := pattern.Expression
		if pattern.CaseInsensitive {
			expression = "(?i:" + expression + ")"
		}
		re, err := regexp.Compile(expression)
		if err != nil {
			return nil, plan, fmt.Errorf("textsearch: compile pattern %q: %w", pattern.ID, err)
		}
		compiled = append(compiled, compiledPattern{source: pattern, re: re})
	}
	sort.Slice(compiled, func(i, j int) bool { return compiled[i].source.ID < compiled[j].source.ID })
	return compiled, plan, nil
}

// normalizedBudget applies explicit plan, option, and conservative defaults.
func normalizedBudget(plan, defaults Budget) Budget {
	if plan.MaxFileBytes <= 0 {
		plan.MaxFileBytes = firstPositive64(defaults.MaxFileBytes, defaultMaxFileBytes)
	}
	if plan.MaxFiles <= 0 {
		plan.MaxFiles = firstPositive(defaults.MaxFiles, defaultMaxFiles)
	}
	if plan.MaxMatches <= 0 {
		plan.MaxMatches = firstPositive(defaults.MaxMatches, defaultMaxMatches)
	}
	if plan.MaxMatchesPerFile <= 0 {
		plan.MaxMatchesPerFile = plan.MaxMatches
	}
	if plan.MaxMatchesPerPattern <= 0 {
		plan.MaxMatchesPerPattern = plan.MaxMatches
	}
	if plan.MaxPatternChecks <= 0 {
		plan.MaxPatternChecks = firstPositive64(defaults.MaxPatternChecks, defaultMaxPatternChecks)
	}
	if plan.Workers <= 0 {
		plan.Workers = firstPositive(defaults.Workers, defaultWorkers)
	}
	if plan.QueueSize <= 0 {
		plan.QueueSize = firstPositive(defaults.QueueSize, defaultQueueSize)
	}
	return plan
}

// firstPositive returns value or fallback when value is not positive.
func firstPositive(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// firstPositive64 returns value or fallback when value is not positive.
func firstPositive64(value, fallback int64) int64 {
	if value > 0 {
		return value
	}
	return fallback
}

type collectSink struct{ matches []Match }

// Accept appends one ordered match.
func (s *collectSink) Accept(_ context.Context, match Match) error {
	s.matches = append(s.matches, match)
	return nil
}

// mergeDiagnostics combines deterministic diagnostic counters.
func mergeDiagnostics(left, right Diagnostics) Diagnostics {
	left.Truncated = left.Truncated || right.Truncated
	left.Reasons = append(left.Reasons, right.Reasons...)
	left.ScannedFiles += right.ScannedFiles
	left.ScannedBytes += right.ScannedBytes
	left.PatternChecks += right.PatternChecks
	if len(right.PatternScannedFiles) > 0 {
		if left.PatternScannedFiles == nil {
			left.PatternScannedFiles = make(map[string]int, len(right.PatternScannedFiles))
		}
		for patternID, count := range right.PatternScannedFiles {
			left.PatternScannedFiles[patternID] += count
		}
	}
	left.SkippedFiles += right.SkippedFiles
	left.FailedFiles += right.FailedFiles
	left.Issues = append(left.Issues, right.Issues...)
	return left
}
