package mcp

const (
	defaultScanBudget = 5000

	truncationLimit      = TruncationReasonLimit
	truncationMaxDepth   = TruncationReasonMaxDepth
	truncationScanBudget = TruncationReasonScanBudget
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
