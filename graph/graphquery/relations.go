package graphquery

import (
	"context"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

const (
	defaultRelationDepth = 1
	maxRelationDepth     = 64
	defaultRelationEdges = 10000
)

// RelationQueryRequest describes a bounded call-relation traversal.
// Reverse queries preserve the original source-to-target edge direction.
type RelationQueryRequest struct {
	NodeID  string
	Profile basetypes.FlowProfile
	Budget  Budget
	Reverse bool
}

// RelationQueryResult contains the unique call edges reached by a relation
// traversal. Truncation reports when a budget stopped the
// traversal before the complete reachable relation set was visited.
type RelationQueryResult struct {
	Edges      []*basetypes.Edge
	Truncation Truncation
}

// QueryRelations executes a bounded call-relation traversal over the query
// engine's graph view. It is the canonical relation-query implementation for
// adapters that need direct and transitive call edges.
func (e *QueryEngine) QueryRelations(ctx context.Context, request RelationQueryRequest) (RelationQueryResult, error) {
	if err := ctx.Err(); err != nil {
		return RelationQueryResult{}, err
	}
	if e == nil || e.view == nil || request.NodeID == "" {
		return RelationQueryResult{}, nil
	}
	maxDepth := request.Budget.MaxDepth
	if maxDepth <= 0 {
		maxDepth = defaultRelationDepth
	}
	if maxDepth > maxRelationDepth {
		maxDepth = maxRelationDepth
	}
	maxEdges := request.Budget.MaxEdges
	if maxEdges <= 0 {
		maxEdges = defaultRelationEdges
	}
	profile := request.Profile
	if profile == "" {
		profile = basetypes.FlowCall
	}
	policy := normalizePolicy(Policy{Profile: profile})
	visited := map[string]struct{}{request.NodeID: {}}
	frontier := []string{request.NodeID}
	result := RelationQueryResult{Edges: make([]*basetypes.Edge, 0, minRelationInt(maxEdges, maxDepth*2))}
	seenEdges := make(map[relationKey]struct{})
	for depth := 0; depth < maxDepth && len(frontier) > 0; depth++ {
		if err := ctx.Err(); err != nil {
			return RelationQueryResult{}, err
		}
		next := make([]string, 0, len(frontier))
		for _, nodeID := range frontier {
			var edges []*basetypes.Edge
			var err error
			if request.Reverse {
				edges, err = e.view.IncomingContext(ctx, nodeID, policy)
			} else {
				edges, err = e.view.OutgoingContext(ctx, nodeID, policy)
			}
			if err != nil {
				return RelationQueryResult{}, err
			}
			for _, edge := range edges {
				if edge == nil {
					continue
				}
				key := relationKey{from: edge.From, to: edge.To, kind: edge.Kind, file: edge.SourceFile, line: edge.Line}
				if _, exists := seenEdges[key]; !exists {
					seenEdges[key] = struct{}{}
					result.Edges = append(result.Edges, edge)
					if len(result.Edges) >= maxEdges {
						result.Truncation.Truncated = true
						break
					}
				}
				nextID := edge.From
				if !request.Reverse {
					nextID = edge.To
				}
				if nextID != "" {
					if _, exists := visited[nextID]; !exists {
						visited[nextID] = struct{}{}
						next = append(next, nextID)
					}
				}
			}
			if result.Truncation.Truncated {
				break
			}
		}
		if result.Truncation.Truncated {
			break
		}
		frontier = next
	}
	if len(frontier) > 0 && len(result.Edges) < maxEdges {
		result.Truncation.Truncated = true
	}
	reason := ""
	if result.Truncation.Truncated {
		if len(result.Edges) >= maxEdges {
			reason = TruncationMaxEdges
		} else {
			reason = TruncationMaxDepth
		}
	}
	result.Truncation.ScannedNodes = len(visited)
	result.Truncation.ScannedEdges = len(result.Edges)
	if reason != "" {
		result.Truncation.Reasons = []string{reason}
	}
	sort.SliceStable(result.Edges, func(i, j int) bool {
		left, right := result.Edges[i], result.Edges[j]
		if left.From != right.From {
			return left.From < right.From
		}
		if left.To != right.To {
			return left.To < right.To
		}
		if left.Kind != right.Kind {
			return left.Kind < right.Kind
		}
		if left.SourceFile != right.SourceFile {
			return left.SourceFile < right.SourceFile
		}
		return left.Line < right.Line
	})
	return result, nil
}

type relationKey struct {
	from string
	to   string
	kind basetypes.EdgeKind
	file string
	line int
}

func minRelationInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
