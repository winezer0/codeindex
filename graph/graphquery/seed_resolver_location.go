package graphquery

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

func filterSeedCandidatesContext(ctx context.Context, candidates map[string]SeedCandidate, query SeedQuery, contextNode *basetypes.Node, resolver *SeedResolver, relations []basetypes.EdgeKind) error {
	if !hasExactSeedLocation(query) {
		return nil
	}
	for id, candidate := range candidates {
		if candidate.Node == nil {
			delete(candidates, id)
			continue
		}
		matches := false
		if query.ContextNodeID != "" {
			if contextNode == nil {
				delete(candidates, id)
				continue
			}
			var err error
			matches, err = exactRelationSiteMatchContext(ctx, resolver, contextNode.ID, candidate.Node, query, relations)
			if err != nil {
				return err
			}
		} else {
			matches = exactDefinitionMatch(candidate.Node, query)
		}
		if !matches {
			delete(candidates, id)
		}
	}
	return nil
}

func exactRelationSiteMatchContext(ctx context.Context, resolver *SeedResolver, callerID string, candidate *basetypes.Node, query SeedQuery, relations []basetypes.EdgeKind) (bool, error) {
	edges, err := resolver.getOutEdges(ctx, callerID)
	if err != nil {
		return false, err
	}
	for _, edge := range edges {
		if edge == nil || !seedRelationAllowed(edge.Kind, relations) || !exactRelationEdgeMatch(edge, candidate, query) {
			continue
		}
		if edgeTargetsCandidateContext(ctx, resolver, edge.To, candidate.ID) {
			return true, nil
		}
	}
	return false, nil
}

func edgeTargetsCandidateContext(ctx context.Context, resolver *SeedResolver, edgeTargetID, candidateID string) bool {
	if edgeTargetID == candidateID {
		return true
	}
	target, err := resolver.getNode(ctx, edgeTargetID)
	if err != nil {
		return false
	}
	candidate, err := resolver.getNode(ctx, candidateID)
	if target != nil && candidate != nil {
		return target.Name == candidate.Name &&
			(target.QualName == "" || candidate.QualName == "" || target.QualName == candidate.QualName)
	}
	parsed := basetypes.ParseUnifiedNodeID(edgeTargetID)
	return parsed.ID != "" && candidate != nil && parsed.Name == candidate.Name &&
		(parsed.Method == "" || parsed.Method == candidate.Name || parsed.Method == candidate.TypeName)
}

func exactRelationEdgeMatch(edge *basetypes.Edge, candidate *basetypes.Node, query SeedQuery) bool {
	if edge == nil || candidate == nil {
		return false
	}
	if query.ExactFilePath != "" && !sameSeedPath(edge.SourceFile, query.ExactFilePath) {
		return false
	}
	if query.ExactLine > 0 && edge.Line != query.ExactLine {
		return false
	}
	if query.ExactEndLine > 0 && edge.Line != query.ExactEndLine {
		return false
	}
	return query.ExactSymbol == "" || seedSymbolMatches(candidate, query.ExactSymbol)
}

// hasExactSeedLocation reports whether strict seed location filtering was requested.
func hasExactSeedLocation(query SeedQuery) bool {
	return query.ExactFilePath != "" || query.ExactLine > 0 || query.ExactEndLine > 0 || query.ExactSymbol != ""
}

// exactDefinitionMatch checks a resolved node against exact definition fields.
func exactDefinitionMatch(node *basetypes.Node, query SeedQuery) bool {
	if node == nil {
		return false
	}
	if query.ExactFilePath != "" && !sameSeedPath(node.FilePath, query.ExactFilePath) {
		return false
	}
	if query.ExactLine > 0 && node.StartLine != query.ExactLine {
		return false
	}
	if query.ExactEndLine > 0 && node.EndLine != query.ExactEndLine {
		return false
	}
	return query.ExactSymbol == "" || seedSymbolMatches(node, query.ExactSymbol)
}

// seedSymbolMatches checks a symbol against both short and qualified node names.
func seedSymbolMatches(node *basetypes.Node, symbol string) bool {
	if node == nil {
		return false
	}
	symbol = strings.TrimSpace(symbol)
	return symbol != "" && (node.Name == symbol || node.QualName == symbol)
}

// sameSeedPath compares normalized source paths using platform case rules.
func sameSeedPath(left, right string) bool {
	left = normalizeSeedPath(left)
	right = normalizeSeedPath(right)
	if left == "" || right == "" {
		return left == right
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

// normalizeSeedPath normalizes separators and redundant path components.
func normalizeSeedPath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(value))
}
