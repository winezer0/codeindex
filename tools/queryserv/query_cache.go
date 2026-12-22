package queryserv

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/internal/snapshotcache"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	queryCacheEntries   = 256
	queryCacheBytes     = 64 << 20
	queryCacheSeparator = "\x00"
)

type sessionQueries struct {
	results  *snapshotcache.Cache[[]byte]
	dispatch *traverse.MethodDispatchCache
}

// newSessionQueries creates one bounded owner for detached query resources.
func newSessionQueries() *sessionQueries {
	return &sessionQueries{results: snapshotcache.New[[]byte](queryCacheEntries, queryCacheBytes), dispatch: traverse.NewMethodDispatchCache(toolscontract.QueryContractVersion)}
}

// close releases caches after all source leases have returned.
func (queries *sessionQueries) close() { queries.results.Close(); queries.dispatch.Close() }

// QueryCacheStats reports reuse observed through one leased Service and operation name.
type QueryCacheStats struct{ Queries, CacheHits int }

// QueryCacheStats reads operation-local statistics without counting another concurrent lease's hits.
func (service *Service) QueryCacheStats(kind string) QueryCacheStats {
	service.cacheStatsMu.Lock()
	defer service.cacheStatsMu.Unlock()
	return service.cacheStats[kind]
}

// recordQueryCache preserves cache provenance separately from evidence and traversal work counters.
func (service *Service) recordQueryCache(kind string, hit bool) {
	service.cacheStatsMu.Lock()
	defer service.cacheStatsMu.Unlock()
	if service.cacheStats == nil {
		service.cacheStats = make(map[string]QueryCacheStats)
	}
	stats := service.cacheStats[kind]
	stats.Queries++
	if hit {
		stats.CacheHits++
	}
	service.cacheStats[kind] = stats
}

// CachedQuery shares immutable serialized results with native Session queries and returns detached values.
// Callers must include every execution input in request; source-only composite operations remain uncached.
// Native flow methods already use this entry; adapters must call them directly rather than wrap them again.
func CachedQuery[T any](ctx context.Context, service *Service, kind string, request any, query func() (T, error)) (result T, hit bool, resultErr error) {
	if ctx == nil {
		return result, false, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return result, false, err
	}
	if service == nil {
		return result, false, toolscontract.ErrNilStore
	}
	defer func() { service.recordQueryCache(kind, hit) }()
	if service.queries == nil {
		result, resultErr = query()
		return
	}
	if _, supported := service.store.(graph_store.ContextSnapshotIdentityReader); !supported {
		result, resultErr = query()
		return
	}
	key, err := queryCacheKey(kind, request)
	if err != nil {
		return result, false, err
	}
	identity, err := service.SnapshotIdentity(ctx)
	if err != nil {
		return result, false, err
	}
	key = toolscontract.QueryContractVersion + queryCacheSeparator + identity + queryCacheSeparator + key
	encoded, hit, err := service.queries.results.Load(ctx, key, func() ([]byte, int64, error) {
		value, queryErr := query()
		payload, encodeErr := json.Marshal(value)
		if encodeErr != nil {
			return nil, 0, errors.Join(queryErr, encodeErr)
		}
		var detached T
		if decodeErr := json.Unmarshal(payload, &detached); decodeErr != nil {
			return nil, 0, errors.Join(queryErr, decodeErr)
		}
		return payload, int64(len(payload)), queryErr
	})
	if len(encoded) > 0 {
		if decodeErr := json.Unmarshal(encoded, &result); decodeErr != nil {
			return result, false, errors.Join(err, decodeErr)
		}
	}
	return result, hit, err
}

// queryCacheKey preserves every execution input, including exact scope text and endpoint order.
func queryCacheKey(kind string, request any) (string, error) {
	payload, err := json.Marshal(request)
	if err != nil {
		return "", err
	}
	return kind + queryCacheSeparator + string(payload), nil
}
