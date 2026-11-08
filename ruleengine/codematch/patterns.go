package codematch

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/rule"
)

const (
	ruleRequired       = "codematch: rule is required"
	invalidCodePattern = "CODE pattern %q: %w"
	patternIdentity    = "%08d:%08d"
	defaultMaxFiles    = 1_000_000
	defaultQueueSize   = 16
)

// Default CODE scan limits preserve the application rule-search policy.
const (
	DefaultMaxFileBytes = 1 * 1024 * 1024
	DefaultMaxMatches   = 1000
)

type patternOwner struct {
	ruleIndex  int
	expression string
	role       rule.EndpointRole
}

// compileRules preserves input indices while isolating invalid definitions.
func compileRules(rules []*rule.Rule, result *Result) ([]textsearch.Pattern, map[string]patternOwner) {
	patterns := make([]textsearch.Pattern, 0)
	owners := make(map[string]patternOwner)
	for index, current := range rules {
		compiled, compiledOwners, err := compileRule(current, index)
		if err != nil {
			result.Errors[index] = err
			continue
		}
		patterns = append(patterns, compiled...)
		for id, owner := range compiledOwners {
			owners[id] = owner
		}
	}
	return patterns, owners
}

// compileRule validates one complete rule before publishing any of its patterns.
func compileRule(current *rule.Rule, index int) ([]textsearch.Pattern, map[string]patternOwner, error) {
	if current == nil {
		return nil, nil, errors.New(ruleRequired)
	}
	extensions, err := current.TextSuffixes()
	if err != nil {
		return nil, nil, err
	}
	entries := patternEntries(current)
	patterns := make([]textsearch.Pattern, 0, len(entries))
	owners := make(map[string]patternOwner, len(entries))
	for position, entry := range entries {
		if _, err := regexp.Compile(entry.expression); err != nil {
			return nil, nil, fmt.Errorf(invalidCodePattern, entry.expression, err)
		}
		id := fmt.Sprintf(patternIdentity, index, position)
		patterns = append(patterns, textsearch.Pattern{ID: id, Expression: entry.expression, Extensions: extensions})
		entry.ruleIndex = index
		owners[id] = entry
	}
	return patterns, owners, nil
}

// patternEntries keeps graph-rule source and sink matches distinguishable.
func patternEntries(current *rule.Rule) []patternOwner {
	entries := make([]patternOwner, 0)
	if current.GetLocate() == rule.LocateCode && (current.GetMode() == rule.ModeCF || current.GetMode() == rule.ModeTF) {
		for _, expression := range current.Sources {
			entries = append(entries, patternOwner{expression: expression, role: rule.EndpointSource})
		}
	}
	for _, expression := range current.Sinks {
		entries = append(entries, patternOwner{expression: expression, role: rule.EndpointSink})
	}
	return entries
}

// searchBudget applies rule-scan defaults while retaining caller limits.
func searchBudget(configured textsearch.Budget, patternCount int) textsearch.Budget {
	budget := configured
	if budget.MaxFileBytes <= 0 {
		budget.MaxFileBytes = DefaultMaxFileBytes
	}
	if budget.MaxFiles <= 0 {
		budget.MaxFiles = defaultMaxFiles
	}
	if budget.MaxMatchesPerPattern <= 0 {
		budget.MaxMatchesPerPattern = DefaultMaxMatches
	}
	if budget.Workers <= 0 {
		budget.Workers = 1
	}
	if budget.QueueSize <= 0 {
		budget.QueueSize = defaultQueueSize
	}
	if budget.MaxMatches <= 0 {
		budget.MaxMatches = budget.MaxMatchesPerPattern * max(1, patternCount)
	}
	if budget.MaxMatchesPerFile <= 0 {
		budget.MaxMatchesPerFile = budget.MaxMatches
	}
	return budget
}
