package contracts

import (
	"context"
	"errors"
	"reflect"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

const routeMetadataConflict = basetypes.RouterDiagnosticMetadataConflict

// CanonicalizeRoutes folds duplicate route events before the graph is published.
// The caller serializes resolution; all replacement edges use the backend's reindex contract.
func CanonicalizeRoutes(ctx context.Context, g graph_store.ContextGraphWriter) error {
	for attempt := 0; attempt < 3; attempt++ {
		err := canonicalizeRoutesAttempt(ctx, g)
		if !errors.Is(err, graph_store.ErrGraphRevisionConflict) {
			return err
		}
	}
	return graph_store.ErrGraphRevisionConflict
}

// canonicalizeRoutesAttempt prepares one revision-bound atomic rewrite.
func canonicalizeRoutesAttempt(ctx context.Context, g graph_store.ContextGraphWriter) error {
	revision, err := g.ProjectionRevisionContext(ctx)
	if err != nil {
		return err
	}
	events, err := g.NodesByKindContext(ctx, basetypes.KindEvent)
	if err != nil {
		return err
	}
	groups := map[string][]*basetypes.Node{}
	for _, n := range events {
		if n == nil || n.Kind != basetypes.KindEvent || n.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute || n.StartLine <= 0 {
			continue
		}
		method := graphrelations.RouteMethod(n)
		if method == "" {
			continue
		}
		key := graphrelations.RouteIdentityKey(n)
		groups[key] = append(groups[key], n)
	}
	duplicate := false
	for _, group := range groups {
		if len(group) > 1 {
			duplicate = true
			break
		}
	}
	if !duplicate {
		return nil
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, g)
	if err != nil {
		return err
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return err
	}
	providers := map[string]int{}
	for _, e := range edges {
		if e.Kind == basetypes.EdgeProvides {
			providers[e.To]++
		}
	}
	redirects := map[string]string{}
	updates := map[string]*basetypes.Node{}
	for _, group := range groups {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			a, b := routeCanonicalScore(group[i], providers), routeCanonicalScore(group[j], providers)
			if a != b {
				return a > b
			}
			return group[i].ID < group[j].ID
		})
		keep := *group[0]
		keep.Meta = graphcopy.CloneMeta(keep.Meta)
		for _, other := range group[1:] {
			if other.ID == keep.ID {
				continue
			}
			redirects[other.ID] = keep.ID
			mergeCanonicalRouteMeta(keep.Meta, other.Meta)
		}
		updates[keep.ID] = &keep
	}
	staged := make([]*basetypes.Node, 0, len(updates))
	// Rewrite exact node references in metadata as well as graph endpoints.
	for _, n := range nodes {
		if _, removed := redirects[n.ID]; removed {
			continue
		}
		copy := *n
		if updated := updates[n.ID]; updated != nil {
			copy = *updated
		}
		copy.Meta = graphcopy.CloneMeta(copy.Meta)
		if rewriteRouteMeta(copy.Meta, redirects) || updates[n.ID] != nil {
			staged = append(staged, &copy)
		}
	}
	batch := make([]graph_store.EdgeReindex, 0)
	for _, e := range edges {
		copy := graphcopy.CloneEdge(e)
		changed := rewriteRouteMeta(copy.Meta, redirects)
		if id := redirects[copy.From]; id != "" {
			copy.From = id
			changed = true
		}
		if id := redirects[copy.To]; id != "" {
			copy.To = id
			changed = true
		}
		if changed {
			key := basetypes.EdgeKeyOf(e)
			batch = append(batch, graph_store.EdgeReindex{Edge: copy, OldKey: &key})
		}
	}
	removed := make([]string, 0, len(redirects))
	for id := range redirects {
		removed = append(removed, id)
	}
	sort.Strings(removed)
	writer, ok := g.(graph_store.ContextGraphRewriter)
	if !ok {
		return graph_store.ErrGraphRewriteUnavailable
	}
	return writer.ApplyGraphRewriteContext(ctx, graph_store.GraphRewrite{ExpectedRevision: revision, Nodes: staged, Edges: graph_store.EdgeMutationFromReindexes(batch), RemoveNodeIDs: removed})
}

// routeCanonicalScore favors facts carrying provider bindings and explicit contracts.
func routeCanonicalScore(n *basetypes.Node, providers map[string]int) int {
	score := providers[n.ID] * 100
	if value, _ := n.Meta[basetypes.MetaContractID].(string); value != "" {
		score += 10
	}
	return score
}

// mergeCanonicalRouteMeta preserves strongest values and records conflicting evidence.
func mergeCanonicalRouteMeta(dst, src map[string]any) {
	conflict := false
	for key, value := range src {
		old, exists := dst[key]
		if !exists || old == nil || old == "" {
			dst[key] = graphcopy.CloneMeta(map[string]any{key: value})[key]
			continue
		}
		merged, differs := mergeRouteMetadataValue(old, value)
		dst[key] = merged
		conflict = conflict || differs
	}
	if conflict {
		values := routeMetadataStrings(dst[basetypes.MetaRouterDiagnostics])
		for _, value := range values {
			if value == routeMetadataConflict {
				return
			}
		}
		dst[basetypes.MetaRouterDiagnostics] = append(values, routeMetadataConflict)
	}
}

// routeMetadataStrings decodes JSON-backed and direct string-list metadata consistently.
func routeMetadataStrings(value any) []string {
	if values, ok := value.([]string); ok {
		return append([]string{}, values...)
	}
	result := []string{}
	if values, ok := value.([]any); ok {
		for _, v := range values {
			text, ok := v.(string)
			if !ok {
				return nil
			}
			result = append(result, text)
		}
		return result
	}
	return nil
}

// unionRouteMetadata retains complementary handler, middleware and diagnostic lists.
func unionRouteMetadata(left, right any) ([]string, bool) {
	a, b := routeMetadataStrings(left), routeMetadataStrings(right)
	if a == nil || b == nil {
		return nil, false
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(a)+len(b))
	for _, value := range append(a, b...) {
		if !seen[value] {
			seen[value] = true
			result = append(result, value)
		}
	}
	return result, true
}

// rewriteRouteMeta recursively replaces exact route references without touching descriptive strings.
func rewriteRouteMeta(meta map[string]any, redirects map[string]string) bool {
	changed := false
	for key, value := range meta {
		replacement, updated := rewriteRouteContainer(key, value, redirects)
		if updated {
			meta[key] = replacement
			changed = true
		}
	}
	return changed
}

// rewriteRouteContainer only rewrites declared node references; other containers are traversed.
func rewriteRouteContainer(key string, value any, redirects map[string]string) (any, bool) {
	switch key {
	case basetypes.MetaContractNodeID, basetypes.MetaContractBindingCandidates, basetypes.MetaCandidateID,
		basetypes.MetaSymbolID, basetypes.MetaRouterCandidateIDs, basetypes.MetaRouterScopeID,
		basetypes.MetaFrameworkRuntimeEntryID, basetypes.MetaFrameworkSourceContractID,
		basetypes.MetaFrameworkTargetCallableID, basetypes.MetaFrameworkTargetValueID,
		basetypes.MetaScopeParent, basetypes.MetaCanonicalCallableID:
		return rewriteRouteValue(value, redirects)
	}
	switch v := value.(type) {
	case map[string]any:
		return v, rewriteRouteMeta(v, redirects)
	case []basetypes.CandidateEvidence:
		result := append([]basetypes.CandidateEvidence(nil), v...)
		changed := false
		for i := range result {
			if id := redirects[result[i].CandidateID]; id != "" {
				result[i].CandidateID = id
				changed = true
			}
		}
		return result, changed
	case []map[string]any:
		changed := false
		for _, item := range v {
			changed = rewriteRouteMeta(item, redirects) || changed
		}
		return v, changed
	case map[string]string:
		changed := false
		for childKey, item := range v {
			replacement, updated := rewriteRouteContainer(childKey, item, redirects)
			if updated {
				v[childKey] = replacement.(string)
				changed = true
			}
		}
		return v, changed
	case []any:
		changed := false
		for index, item := range v {
			replacement, updated := rewriteRouteContainer("", item, redirects)
			if updated {
				v[index] = replacement
				changed = true
			}
		}
		return v, changed
	}
	return value, false
}

// rewriteRouteValue handles JSON-compatible metadata containers.
func rewriteRouteValue(value any, redirects map[string]string) (any, bool) {
	switch v := value.(type) {
	case string:
		if target := redirects[v]; target != "" {
			return target, true
		}
	case map[string]any:
		return v, rewriteRouteMeta(v, redirects)
	case []string:
		changed := false
		for i, id := range v {
			if target := redirects[id]; target != "" {
				v[i] = target
				changed = true
			}
		}
		return v, changed
	case []any:
		changed := false
		for i, item := range v {
			replacement, updated := rewriteRouteValue(item, redirects)
			if updated {
				v[i] = replacement
				changed = true
			}
		}
		return v, changed
	}
	return value, false
}

// mergeRouteMetadataValue combines complementary containers while preserving conflicting scalar values.
func mergeRouteMetadataValue(old, value any) (any, bool) {
	if reflect.DeepEqual(old, value) {
		return old, false
	}
	if nested, ok := old.(map[string]any); ok {
		if incoming, ok := value.(map[string]any); ok {
			mergeCanonicalRouteMeta(nested, incoming)
			return nested, false
		}
	}
	if merged, ok := unionRouteMetadata(old, value); ok {
		return merged, false
	}
	return old, true
}
