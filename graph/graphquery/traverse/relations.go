package traverse

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultRelationDepth = 1
	maxRelationDepth     = 64
	defaultRelationEdges = DefaultMaxEdges
)

// MaxRelationDepth is the hard safety cap for relation traversal depth.
const MaxRelationDepth = maxRelationDepth

// QueryRelations executes a bounded call-relation traversal over the query
// engine's graph view. It is the canonical relation-query implementation for
// adapters that need direct and transitive call edges.
func (e *Engine) QueryRelations(ctx context.Context, request RelationQueryRequest) (RelationQueryResult, error) {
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
		maxEdges = DefaultMaxEdges
	}
	profile := request.Profile
	if profile == "" {
		profile = basetypes.FlowCall
	}
	policy := querypolicy.Normalize(Policy{
		Profile:                  profile,
		Budget:                   request.Budget,
		AllowedKinds:             append([]basetypes.EdgeKind(nil), request.AllowedKinds...),
		Confidence:               request.Confidence,
		IncludeDynamicCandidates: request.IncludeDynamicCandidates,
	})
	rootAllowed, err := e.relationNodeAllowed(ctx, request.NodeID, request.Scope)
	if err != nil {
		return RelationQueryResult{}, err
	}
	if !rootAllowed {
		return RelationQueryResult{}, nil
	}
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
				nextID := edge.From
				if !request.Reverse {
					nextID = edge.To
				}
				allowed, scopeErr := e.relationNodeAllowed(ctx, nextID, request.Scope)
				if scopeErr != nil {
					return RelationQueryResult{}, scopeErr
				}
				if !allowed {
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
			reason = graphquery.TruncationMaxEdges
		} else {
			reason = graphquery.TruncationMaxDepth
		}
	}
	result.Truncation.ScannedNodes = len(visited)
	result.Truncation.ScannedEdges = len(result.Edges)
	if reason != "" {
		result.Truncation.Reasons = []string{reason}
	}
	return result, nil
}

func (e *Engine) relationNodeAllowed(ctx context.Context, nodeID string, scope NodeScope) (bool, error) {
	if nodeID == "" || scope == (NodeScope{}) || basetypes.IsUnresolvedTarget(nodeID) {
		return true, nil
	}
	node, err := e.view.ContextReader().GetNodeContext(ctx, nodeID)
	if err != nil {
		return false, err
	}
	if node == nil {
		return false, nil
	}
	return (scope.WorkspaceID == "" || node.WorkspaceID == scope.WorkspaceID) &&
		(scope.RepoPrefix == "" || node.RepoPrefix == scope.RepoPrefix) &&
		(scope.ProjectID == "" || node.ProjectID == scope.ProjectID) &&
		(scope.ScopeID == "" || node.ScopeID == scope.ScopeID) &&
		(scope.Package == "" || node.PkgName == scope.Package) &&
		(scope.Language == "" || strings.EqualFold(node.Language, scope.Language)), nil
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
