package graphquery

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SeedResolver resolves exact and context-aware fuzzy source/sink symbols.
type SeedResolver struct {
	reader         graph_store.Reader
	contextReader  graph_store.ContextGraphReader
	binding        graph_store.ImportBindingReader
	contextBinding graph_store.ContextImportBindingReader
}

// NewSeedResolver creates a resolver over a read-only graph and optional import bindings.
// Deprecated: use NewContextSeedResolver for production queries.
func NewSeedResolver(reader graph_store.Reader) *SeedResolver {
	resolver := &SeedResolver{reader: reader}
	if contextReader, ok := reader.(graph_store.ContextGraphReader); ok {
		resolver.contextReader = contextReader
	}
	if binding, ok := reader.(graph_store.ImportBindingReader); ok {
		resolver.binding = binding
	}
	return resolver
}

// NewContextSeedResolver creates a resolver without retaining the legacy
// Reader contract. Optional import bindings are discovered independently of
// the graph query interface.
func NewContextSeedResolver(reader graph_store.ContextQueryReader) *SeedResolver {
	resolver := &SeedResolver{contextReader: reader}
	if binding, ok := any(reader).(graph_store.ContextImportBindingReader); ok {
		resolver.contextBinding = binding
	}
	if binding, ok := any(reader).(graph_store.ImportBindingReader); ok {
		resolver.binding = binding
	}
	return resolver
}

// Resolve returns ranked nodes matching a seed query without mutating the graph.
func (r *SeedResolver) Resolve(ctx context.Context, query SeedQuery, policy SeedResolvePolicy) ([]SeedCandidate, error) {
	if r == nil || (r.reader == nil && r.contextReader == nil) {
		return nil, nil
	}
	policy = normalizeSeedPolicy(policy)
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	parts := parseSeedParts(query)
	contextNode, err := r.contextNode(ctx, query)
	if err != nil {
		return nil, err
	}
	bindings, err := r.importBindings(ctx, query, contextNode)
	if err != nil {
		return nil, err
	}
	receiver, err := r.inferReceiver(ctx, contextNode, query, parts.receiver)
	if err != nil {
		return nil, err
	}
	candidates := make(map[string]SeedCandidate)

	if err := r.addExactCandidates(ctx, candidates, query); err != nil {
		return nil, err
	}
	if len(candidates) == 0 || query.ContextNodeID != "" {
		if err := r.resolveCallerCalls(ctx, candidates, query, parts, contextNode, bindings, receiver, policy); err != nil {
			return nil, err
		}
	}
	if policy.AllowFuzzy && len(candidates) == 0 {
		if err := r.addNameCandidates(ctx, candidates, query, parts, contextNode, bindings, receiver, policy); err != nil {
			return nil, err
		}
	}
	if err := filterSeedCandidatesContext(ctx, candidates, query, contextNode, r, policy.Relations); err != nil {
		return nil, err
	}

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

func (r *SeedResolver) addExactCandidates(ctx context.Context, candidates map[string]SeedCandidate, query SeedQuery) error {
	ids := make([]string, 0, 2)
	if query.NodeID != "" {
		ids = append(ids, query.NodeID)
	}
	if query.Text != "" {
		ids = append(ids, strings.TrimSpace(query.Text))
	}
	for _, id := range ids {
		node, err := r.getNode(ctx, id)
		if err != nil {
			return err
		}
		if node != nil && seedScopeMatches(node, query, nil) {
			mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact node id"})
		}
	}
	qualName := query.QualName
	if qualName == "" && query.Text != "" && !looksLikeExpression(query.Text) {
		qualName = strings.TrimSpace(query.Text)
	}
	if qualName != "" {
		node, err := r.getNodeByQualName(ctx, qualName)
		if err != nil {
			return err
		}
		if node != nil && seedScopeMatches(node, query, nil) {
			mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact qualified name"})
		}
	}
	return nil
}

func (r *SeedResolver) getNode(ctx context.Context, id string) (*basetypes.Node, error) {
	if r.contextReader != nil {
		return r.contextReader.GetNodeContext(ctx, id)
	}
	return r.reader.GetNode(id), nil
}

func (r *SeedResolver) getNodeByQualName(ctx context.Context, qualName string) (*basetypes.Node, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	// Reader has no context-aware qualified-name lookup. The V2 path scans the
	// context-aware node snapshot so it does not silently call GetNodeByQualName.
	if r.contextReader != nil {
		nodes, err := r.contextReader.AllNodesContext(ctx)
		if err != nil {
			return nil, err
		}
		for _, node := range nodes {
			if node != nil && node.QualName == qualName {
				return node, nil
			}
		}
		return nil, nil
	}
	return r.reader.GetNodeByQualName(qualName), nil
}
