package seed

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SeedResolver resolves exact and context-aware fuzzy source/sink symbols.
type SeedResolver struct {
	contextReader  graph_store.ContextGraphReader
	contextBinding graph_store.ScopedImportBindingReader
}

// NewSeedResolver creates a resolver over the strict context-aware graph
// reader. Optional import bindings are discovered independently.
func NewSeedResolver(reader graph_store.ContextQueryReader) *SeedResolver {
	resolver := &SeedResolver{contextReader: reader}
	if binding, ok := any(reader).(graph_store.ScopedImportBindingReader); ok {
		resolver.contextBinding = binding
	}
	return resolver
}

// Resolve returns ranked nodes matching a seed query without mutating the graph.
func (r *SeedResolver) Resolve(ctx context.Context, query SeedQuery, policy SeedResolvePolicy) ([]SeedCandidate, error) {
	resolution, err := r.ResolveDetailed(ctx, query, policy)
	return resolution.Candidates, err
}

// ResolveDetailed returns ranked candidates with explicit truncation state.
func (r *SeedResolver) ResolveDetailed(ctx context.Context, query SeedQuery, policy SeedResolvePolicy) (SeedResolution, error) {
	if r == nil || r.contextReader == nil {
		return SeedResolution{}, nil
	}
	policy = normalizeSeedPolicy(policy)
	if err := contextError(ctx); err != nil {
		return SeedResolution{}, err
	}
	parts := parseSeedParts(query)
	contextNode, err := r.contextNode(ctx, query)
	if err != nil {
		return SeedResolution{}, err
	}
	bindings, err := r.importBindings(ctx, query, contextNode)
	if err != nil {
		return SeedResolution{}, err
	}
	receiver, err := r.inferReceiver(ctx, contextNode, query, parts.receiver)
	if err != nil {
		return SeedResolution{}, err
	}
	candidates := make(map[string]SeedCandidate)
	if err := r.addExactCandidates(ctx, candidates, query, policy); err != nil {
		return SeedResolution{}, err
	}
	if len(candidates) == 0 || query.ContextNodeID != "" {
		if err := r.resolveCallerCalls(ctx, candidates, query, parts, contextNode, bindings, receiver, policy); err != nil {
			return SeedResolution{}, err
		}
	}
	allowFuzzy := policy.AllowFuzzy && (!policy.RequireQualifiedIdentity || parts.packagePath != "")
	if allowFuzzy && len(candidates) == 0 {
		if err := r.addNameCandidates(ctx, candidates, query, parts, contextNode, bindings, receiver, policy); err != nil {
			return SeedResolution{}, err
		}
	}
	if err := filterSeedCandidatesContext(ctx, candidates, query, contextNode, r, policy.Relations); err != nil {
		return SeedResolution{}, err
	}
	result, truncated := rankedCandidatesDetailed(candidates, policy)
	markAmbiguous(result)
	markExactDeclarationAliases(result)
	return SeedResolution{Candidates: result, CandidateCount: eligibleSeedCandidateCount(candidates, policy), Truncated: truncated}, nil
}

type exactDeclarationLocation struct {
	filePath    string
	name        string
	language    string
	workspaceID string
	repoPrefix  string
	projectID   string
	scopeID     string
	packageName string
	line        int
}

// markExactDeclarationAliases groups graph nodes that encode the same exact
// source declaration with different parser node kinds (for example, Python
// local and variable nodes at one assignment location).
func markExactDeclarationAliases(candidates []SeedCandidate) {
	groups := make(map[exactDeclarationLocation][]int)
	for index, candidate := range candidates {
		node := candidate.Node
		if !candidate.Exact || node == nil || node.FilePath == "" || node.Name == "" || node.Language == "" || node.ScopeID == "" || node.StartLine <= 0 {
			continue
		}
		location := exactDeclarationLocation{
			filePath: node.FilePath, name: node.Name, language: node.Language,
			workspaceID: node.WorkspaceID, repoPrefix: node.RepoPrefix, projectID: node.ProjectID,
			scopeID: node.ScopeID, packageName: node.PkgName, line: node.StartLine,
		}
		groups[location] = append(groups[location], index)
	}
	for _, indexes := range groups {
		if len(indexes) < 2 {
			continue
		}
		for _, index := range indexes {
			candidates[index].IdentityConstrained = true
		}
	}
}

func normalizeSeedPolicy(policy SeedResolvePolicy) SeedResolvePolicy {
	if policy.MaxCandidates <= 0 {
		policy.MaxCandidates = 20
	}
	return policy
}
func (r *SeedResolver) addExactCandidates(ctx context.Context, candidates map[string]SeedCandidate, query SeedQuery, policy SeedResolvePolicy) error {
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
			mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact node id", Exact: true, ExactIdentity: true})
		}
	}
	qualName := normalizeSeedTextForLanguage(query.Language, query.QualName)
	if qualName == "" && policy.AllowTextIdentityLookup && query.Text != "" {
		qualName = normalizeSeedTextForLanguage(query.Language, query.Text)
	}
	if qualName != "" {
		nodes, err := r.getNodesByQualName(ctx, qualName)
		if err != nil {
			return err
		}
		for _, node := range nodes {
			if seedScopeMatches(node, query, nil) {
				mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact qualified name", Exact: true, ExactIdentity: true})
			}
		}
	}
	if policy.AllowTextIdentityLookup && query.QualName == "" && isBareSeedName(query.Text) {
		nodes, err := r.getNodesByName(ctx, strings.TrimSpace(query.Text))
		if err != nil {
			return err
		}
		for _, node := range nodes {
			if seedScopeMatches(node, query, nil) {
				mergeCandidate(candidates, SeedCandidate{Node: node, Score: seedScoreExact, Reason: "exact symbol name", Exact: true})
			}
		}
	}
	return nil
}
func (r *SeedResolver) getNode(ctx context.Context, id string) (*basetypes.Node, error) {
	return r.contextReader.GetNodeContext(ctx, id)
}
func (r *SeedResolver) getNodesByQualName(ctx context.Context, qualName string) ([]*basetypes.Node, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	nodes, err := r.queryNodes(ctx, graph_store.NodeQuery{QualNames: []string{qualName}})
	if err != nil {
		return nil, err
	}
	var matches []*basetypes.Node
	for _, node := range nodes {
		if node != nil && node.QualName == qualName {
			matches = append(matches, node)
		}
	}
	return matches, nil
}

func (r *SeedResolver) getNodesByName(ctx context.Context, name string) ([]*basetypes.Node, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	nodes, err := r.queryNodes(ctx, graph_store.NodeQuery{Names: []string{name}})
	if err != nil {
		return nil, err
	}
	var matches []*basetypes.Node
	for _, node := range nodes {
		if node != nil && node.Name == name {
			matches = append(matches, node)
		}
	}
	return matches, nil
}

func isBareSeedName(value string) bool {
	return value != "" && !strings.ContainsAny(strings.TrimSpace(value), "/.()") && !strings.Contains(value, "::")
}
