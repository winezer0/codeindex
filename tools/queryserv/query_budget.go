package queryserv

import toolscontract "github.com/winezer0/codeindex/tools/toolscontract"

const (
	defaultScanBudget    = 5000
	truncationLimit      = toolscontract.TruncationReasonLimit
	truncationMaxDepth   = toolscontract.TruncationReasonMaxDepth
	truncationScanBudget = toolscontract.TruncationReasonScanBudget
)

type queryBudget struct {
	limit      int
	maxDepth   int
	scanBudget int
}
type queryStats struct {
	scannedNodes     int
	scannedEdges     int
	truncated        bool
	truncationReason string
}
type queryBudgetTracker struct {
	remaining int
	stats     queryStats
}

func newQueryBudgetTracker(scanBudget int) *queryBudgetTracker {
	return &queryBudgetTracker{remaining: positiveOrDefault(scanBudget, defaultScanBudget)}
}
func (t *queryBudgetTracker) allowNode() bool {
	if t.remaining <= 0 {
		t.stats.truncate(truncationScanBudget)
		return false
	}
	t.remaining--
	t.stats.scannedNodes++
	return true
}
func (t *queryBudgetTracker) allowEdges(count int) int {
	if count > t.remaining {
		t.stats.scannedEdges += t.remaining
		t.remaining = 0
		t.stats.truncate(truncationScanBudget)
		return 0
	}
	t.remaining -= count
	t.stats.scannedEdges += count
	return t.remaining
}
func (t *queryBudgetTracker) consumeResult(nodes, edges int, truncated bool, reason string) {
	t.stats.scannedNodes += nodes
	t.allowEdges(edges)
	if truncated {
		t.stats.truncate(reason)
	}
}
func normalizeBudget(limit, maxDepth, scanBudget int) queryBudget {
	return queryBudget{
		limit:      positiveOrDefault(limit, defaultLimit),
		maxDepth:   positiveOrDefault(maxDepth, defaultMaxDepth),
		scanBudget: positiveOrDefault(scanBudget, defaultScanBudget),
	}
}
func positiveOrDefault(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}
func (s *queryStats) truncate(reason string) {
	if s.truncated && truncationPriority(s.truncationReason) >= truncationPriority(reason) {
		return
	}
	s.truncated = true
	s.truncationReason = reason
}
func truncationPriority(reason string) int {
	switch reason {
	case truncationScanBudget:
		return 3
	case truncationLimit:
		return 2
	case truncationMaxDepth:
		return 1
	default:
		return 0
	}
}
