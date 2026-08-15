package graphquery

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// SeedResolver resolves exact and context-aware fuzzy source/sink symbols.
type SeedResolver struct {
	reader  graph_store.Reader
	binding graph_store.ImportBindingReader
}

// NewSeedResolver creates a resolver over a read-only graph and optional import bindings.
func NewSeedResolver(reader graph_store.Reader) *SeedResolver {
	resolver := &SeedResolver{reader: reader}
	if binding, ok := reader.(graph_store.ImportBindingReader); ok {
		resolver.binding = binding
	}
	return resolver
}

// Resolve returns ranked nodes matching a seed query without mutating the graph.
func (r *SeedResolver) Resolve(ctx context.Context, query SeedQuery, policy SeedResolvePolicy) ([]SeedCandidate, error) {
	if r == nil || r.reader == nil {
		return nil, nil
	}
	policy = normalizeSeedPolicy(policy)
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	parts := parseSeedParts(query)
	contextNode := r.contextNode(query)
	bindings, err := r.importBindings(query, contextNode)
	if err != nil {
		return nil, err
	}
	receiver := r.inferReceiver(contextNode, query, parts.receiver)
	candidates := make(map[string]SeedCandidate)

	r.addExactCandidates(candidates, query)
	if len(candidates) == 0 || query.ContextNodeID != "" {
		r.resolveCallerCalls(candidates, query, parts, contextNode, bindings, receiver, policy)
	}
	if policy.AllowFuzzy && len(candidates) == 0 {
		r.addNameCandidates(candidates, query, parts, contextNode, bindings, receiver, policy)
	}
	filterSeedCandidates(candidates, query, contextNode, r.reader, policy.Relations)

	result := rankedCandidates(candidates, policy)
	markAmbiguous(result)
	return result, nil
}

func normalizeSeedPolicy(policy SeedResolvePolicy) SeedResolvePolicy {
	if policy.MaxCandidates <= 0 {
		policy.MaxCandidates = 20
	}
	return policy
}

func (r *SeedResolver) addExactCandidates(candidates map[string]SeedCandidate, query SeedQuery) {
	ids := make([]string, 0, 2)
	if query.NodeID != "" {
		ids = append(ids, query.NodeID)
	}
	if query.Text != "" {
		ids = append(ids, strings.TrimSpace(query.Text))
	}
	for _, id := range ids {
		if node := r.reader.GetNode(id); node != nil && seedScopeMatches(node, query, nil) {
			mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact node id"})
		}
	}
	qualName := query.QualName
	if qualName == "" && query.Text != "" && !looksLikeExpression(query.Text) {
		qualName = strings.TrimSpace(query.Text)
	}
	if qualName != "" {
		if node := r.reader.GetNodeByQualName(qualName); node != nil && seedScopeMatches(node, query, nil) {
			mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact qualified name"})
		}
	}
}
