package flowhttp

import (
	"errors"
	"math"
	"sort"
	"strings"
)

const (
	flowPathSortConfidence = "confidence"
	flowPathSortShortest   = "shortest"
	flowPathSortLongest    = "longest"
	flowPathSortOriginal   = "original"
)

func normalizeFlowPathSort(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return flowPathSortConfidence, nil
	}
	switch value {
	case flowPathSortConfidence, flowPathSortShortest, flowPathSortLongest, flowPathSortOriginal:
		return value, nil
	default:
		return "", errors.New("invalid path_sort")
	}
}

// sortFlowPaths applies the public result ordering without mutating path contents.
func sortFlowPaths(paths []flowPath, mode string) {
	if len(paths) < 2 || mode == flowPathSortOriginal {
		return
	}
	sort.SliceStable(paths, func(i, j int) bool {
		left, right := paths[i], paths[j]
		switch mode {
		case flowPathSortShortest:
			if len(left.Edges) != len(right.Edges) {
				return len(left.Edges) < len(right.Edges)
			}
		case flowPathSortLongest:
			if len(left.Edges) != len(right.Edges) {
				return len(left.Edges) > len(right.Edges)
			}
		default:
			if flowPathConfidence(left) != flowPathConfidence(right) {
				return flowPathConfidence(left) > flowPathConfidence(right)
			}
			if len(left.Edges) != len(right.Edges) {
				return len(left.Edges) < len(right.Edges)
			}
		}
		if flowPathConfidence(left) != flowPathConfidence(right) {
			return flowPathConfidence(left) > flowPathConfidence(right)
		}
		return flowPathStableKey(left) < flowPathStableKey(right)
	})
}

func flowPathConfidence(path flowPath) float64 {
	if math.IsNaN(path.Confidence) || math.IsInf(path.Confidence, 0) || path.Confidence <= 0 {
		return 0
	}
	return path.Confidence
}

func flowPathStableKey(path flowPath) string {
	parts := make([]string, 0, len(path.Nodes)+len(path.Edges)+2)
	parts = append(parts, path.SourceID, path.TargetID)
	for _, node := range path.Nodes {
		if node != nil {
			parts = append(parts, node.ID)
		}
	}
	for _, edge := range path.Edges {
		if edge != nil {
			parts = append(parts, edge.From, edge.Kind, edge.To)
		}
	}
	return strings.Join(parts, "\x00")
}

func cloneFlowSlotMap(input map[string][]int) map[string][]int {
	if len(input) == 0 {
		return make(map[string][]int)
	}
	result := make(map[string][]int, len(input))
	for key, values := range input {
		result[key] = append([]int(nil), values...)
	}
	return result
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
