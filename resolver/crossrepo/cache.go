package crossrepo

import (
	"context"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type scopeCache struct {
	mu                 sync.Mutex
	store              graph_store.ContextReader
	nodeByQualName     map[string]*basetypes.Node
	candidatesBySymbol map[string][]*basetypes.Node
}

func newScopeCache(g graph_store.ContextReader) *scopeCache {
	return &scopeCache{
		store:              g,
		nodeByQualName:     make(map[string]*basetypes.Node),
		candidatesBySymbol: make(map[string][]*basetypes.Node),
	}
}

func (c *scopeCache) CachedGetNodeByQualName(ctx context.Context, qualName string) (*basetypes.Node, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n, ok := c.nodeByQualName[qualName]; ok {
		if n != nil {
			return n, nil
		}
		return nil, nil
	}
	n, err := graph_store.ReadNodeByQualNameStrict(ctx, c.store, qualName)
	if err != nil {
		return nil, err
	}
	c.nodeByQualName[qualName] = n
	return n, nil
}

func (c *scopeCache) Candidates(ctx context.Context, wsID, name string) ([]*basetypes.Node, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cacheKey := wsID + "\x00" + name
	if cached, ok := c.candidatesBySymbol[cacheKey]; ok {
		return cached, nil
	}
	var result []*basetypes.Node
	nodes, err := graph_store.ReadNodesByNameStrict(ctx, c.store, name)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.Kind != basetypes.KindFunction && n.Kind != basetypes.KindMethod {
			continue
		}
		if isCanonicalUnresolvedTarget(n.ID) || isCanonicalExternalTarget(n.ID) {
			continue
		}
		if wsID != "" {
			same, err := sameWorkspace(ctx, c.store, n.ID, wsID)
			if err != nil {
				return nil, err
			}
			if !same {
				continue
			}
		}
		result = append(result, n)
	}
	c.candidatesBySymbol[cacheKey] = result
	return result, nil
}

func From(g graph_store.ContextReader) *scopeCache {
	return newScopeCache(g)
}
