package codeanchor

import (
	"sort"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type candidateScore struct {
	candidate     Candidate
	coverage      bool
	intersection  int
	size          int
	columnExact   bool
	startDistance int
	kindRank      int
}

// rankCandidates orders every eligible unique node before applying the caller's output bound.
func rankCandidates(nodes []*toolscontract.NodeInfo, target SourceRange, sourceRoot string) []Candidate {
	scored := make([]candidateScore, 0, len(nodes))
	seen := make(map[string]struct{}, len(nodes))
	for _, node := range nodes {
		if node == nil || node.ID == "" || !sameFile(node.FilePath, target.FilePath, sourceRoot) {
			continue
		}
		if _, exists := seen[node.ID]; exists {
			continue
		}
		seen[node.ID] = struct{}{}
		metrics, ok := overlapMetrics(node, target)
		if !ok {
			continue
		}
		scored = append(scored, candidateScore{
			candidate: Candidate{
				MatchedNode:    node,
				Relation:       rangeRelation(node, target),
				LocationSource: StatusMatched,
				MatchScore:     metrics.score,
				IsValueNode:    basetypes.IsValueLikeNodeKind(basetypes.NodeKind(node.Kind)),
			},
			coverage:      metrics.coverage,
			intersection:  metrics.intersection,
			size:          metrics.size,
			columnExact:   metrics.columnExact,
			startDistance: metrics.startDistance,
			kindRank:      nodeKindRank(node.Kind),
		})
	}
	sort.SliceStable(scored, func(i, j int) bool {
		left, right := scored[i], scored[j]
		if left.coverage != right.coverage {
			return left.coverage
		}
		if left.intersection != right.intersection {
			return left.intersection > right.intersection
		}
		if left.size != right.size {
			return left.size < right.size
		}
		if left.columnExact != right.columnExact {
			return left.columnExact
		}
		if left.startDistance != right.startDistance {
			return left.startDistance < right.startDistance
		}
		if left.kindRank != right.kindRank {
			return left.kindRank > right.kindRank
		}
		return left.candidate.MatchedNode.ID < right.candidate.MatchedNode.ID
	})
	result := make([]Candidate, 0, len(scored))
	for _, item := range scored {
		result = append(result, item.candidate)
	}
	return result
}

// rangeRelation classifies how a graph node range relates to the matched code range.
func rangeRelation(node *toolscontract.NodeInfo, target SourceRange) RangeRelation {
	kind := basetypes.NodeKind(node.Kind)
	if kind == basetypes.KindFile || kind == basetypes.KindPackage || kind == basetypes.KindModule {
		return RelationContainer
	}
	nodeEnd := node.EndLine
	if nodeEnd < node.StartLine {
		nodeEnd = node.StartLine
	}
	targetEnd := target.EndLine
	if targetEnd < target.StartLine {
		targetEnd = target.StartLine
	}
	if node.StartLine == target.StartLine && nodeEnd == targetEnd {
		return RelationExact
	}
	if node.StartLine <= target.StartLine && nodeEnd >= targetEnd {
		return RelationEnclosing
	}
	return RelationContained
}

type overlapResult struct {
	coverage      bool
	intersection  int
	size          int
	columnExact   bool
	startDistance int
	score         int
}

// overlapMetrics compares project-coordinate line and column intervals.
func overlapMetrics(node *toolscontract.NodeInfo, target SourceRange) (overlapResult, bool) {
	nodeStartLine, nodeEndLine := node.StartLine, node.EndLine
	if nodeStartLine < 1 {
		return overlapResult{}, false
	}
	if nodeEndLine < nodeStartLine {
		nodeEndLine = nodeStartLine
	}
	targetEndLine := target.EndLine
	if targetEndLine < target.StartLine {
		targetEndLine = target.StartLine
	}
	if nodeEndLine < target.StartLine || targetEndLine < nodeStartLine {
		return overlapResult{}, false
	}
	nodeHasColumns := node.StartCol > 0 && node.EndCol > 0
	targetHasColumns := target.StartCol > 0 && target.EndCol > 0
	if nodeHasColumns && targetHasColumns && nodeStartLine == nodeEndLine && target.StartLine == targetEndLine {
		if node.EndCol < target.StartCol || target.EndCol < node.StartCol {
			return overlapResult{}, false
		}
	}
	startLine := max(nodeStartLine, target.StartLine)
	endLine := min(nodeEndLine, targetEndLine)
	intersection := endLine - startLine + 1
	size := (nodeEndLine-nodeStartLine+1)*100000 + max(0, node.EndCol-node.StartCol)
	coverage := containsRange(node, target)
	columnExact := nodeHasColumns && targetHasColumns
	if columnExact && nodeStartLine == target.StartLine && nodeEndLine == targetEndLine {
		intersection = max(1, min(node.EndCol, target.EndCol)-max(node.StartCol, target.StartCol)+1)
	}
	startDistance := abs(nodeStartLine-target.StartLine)*100000 + abs(max(0, node.StartCol)-max(0, target.StartCol))
	score := intersection
	if coverage {
		score += 100000
	}
	if columnExact {
		score += 1000
	}
	return overlapResult{
		coverage: coverage, intersection: intersection, size: size,
		columnExact: columnExact, startDistance: startDistance, score: score,
	}, true
}

// containsRange reports complete enclosure without inventing unknown columns.
func containsRange(node *toolscontract.NodeInfo, target SourceRange) bool {
	nodeEndLine := max(node.StartLine, node.EndLine)
	targetEndLine := max(target.StartLine, target.EndLine)
	if node.StartLine > target.StartLine || nodeEndLine < targetEndLine {
		return false
	}
	if node.StartLine == target.StartLine && node.EndLine == targetEndLine &&
		node.StartCol > 0 && node.EndCol > 0 && target.StartCol > 0 && target.EndCol > 0 {
		return node.StartCol <= target.StartCol && node.EndCol >= target.EndCol
	}
	return true
}

// sameFile compares repository and absolute forms using the native path contract.
func sameFile(left, right, sourceRoot string) bool {
	leftPaths := pathVariants(left, sourceRoot)
	rightPaths := pathVariants(right, sourceRoot)
	for _, leftPath := range leftPaths {
		for _, rightPath := range rightPaths {
			if leftPath == rightPath {
				return true
			}
		}
	}
	return false
}

// nodeKindRank retains the existing callable/value ordering for overlapping source ranges.
func nodeKindRank(kind basetypes.NodeKind) int {
	switch basetypes.NodeKind(kind) {
	case basetypes.KindFunction, basetypes.KindMethod:
		return 100
	case basetypes.KindClosure:
		return 95
	case basetypes.KindParam:
		return 80
	case basetypes.KindField, basetypes.KindVariable, basetypes.KindLocal, basetypes.KindConstant:
		return 70
	default:
		return 10
	}
}

// abs returns the non-negative distance between bounded source coordinates.
func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
