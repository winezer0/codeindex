package crossrepo

import (
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// scopeCache provides memoized per-symbol, per-workspace candidate resolution.
// Keyed by (workspaceID, symbolName) to avoid redundant graph scans.
type scopeCache struct {
	mu    sync.Mutex
	store graph_store.Store
	// nodeByQualName caches qualified-name → node lookups
	nodeByQualName map[string]*basetypes.Node
	// candidatesBySymbol caches (wsID, name) → []Node
	candidatesBySymbol map[string][]*basetypes.Node
}

func newScopeCache(g graph_store.Store) *scopeCache {
	return &scopeCache{
		store:              g,
		nodeByQualName:     make(map[string]*basetypes.Node),
		candidatesBySymbol: make(map[string][]*basetypes.Node),
	}
}

// CachedGetNodeByQualName returns a node by its qualified name, caching the result.
func (c *scopeCache) CachedGetNodeByQualName(qualName string) *basetypes.Node {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n, ok := c.nodeByQualName[qualName]; ok {
		if n != nil {
			return n
		}
		return nil
	}
	n := c.store.GetNodeByQualName(qualName)
	c.nodeByQualName[qualName] = n
	return n
}

// Candidates returns matching nodes for a symbol name within a workspace,
// filtered to callable kinds (function/method). Excludes unresolved targets.
func (c *scopeCache) Candidates(wsID, name string) []*basetypes.Node {
	c.mu.Lock()
	defer c.mu.Unlock()
	cacheKey := wsID + "\x00" + name
	if cached, ok := c.candidatesBySymbol[cacheKey]; ok {
		return cached
	}
	var result []*basetypes.Node
	for _, n := range c.store.FindNodesByName(name) {
		if n == nil {
			continue
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		if isUnresolvedTarget(n.ID) {
			continue
		}
		if !sameWorkspace(c.store, n.ID, wsID) {
			continue
		}
		result = append(result, n)
	}
	c.candidatesBySymbol[cacheKey] = result
	return result
}

// From builds a cache scoped to a specific store.
func From(g graph_store.Store) *scopeCache {
	return newScopeCache(g)
}

func isUnresolvedTarget(id string) bool {
	return strings.HasPrefix(id, basetypes.UnresolvedNodePrefix) || strings.HasPrefix(id, basetypes.ExternalNodePrefix)
}
