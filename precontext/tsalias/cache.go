// Package tsaliascache caches repository-level TypeScript path-alias context.
package tsalias

import (
	"context"
	"path"
	"strings"
	"sync"
)

// Cache manages a read-only cache from repo prefix to tsalias Collection.
type Cache struct {
	cache   map[string]*Collection
	cacheMu sync.Mutex
}

// New creates an empty TypeScript path-alias context cache.
func New() *Cache {
	return &Cache{cache: make(map[string]*Collection)}
}

// LoadCollection loads and caches the tsalias collection for a repository.
func (c *Cache) LoadCollection(repoPrefix, rootPath string) *Collection {
	collection, _ := c.LoadCollectionContext(context.Background(), repoPrefix, rootPath)
	return collection
}

// LoadCollectionContext loads and caches aliases while honoring cancellation.
func (c *Cache) LoadCollectionContext(ctx context.Context, repoPrefix, rootPath string) (*Collection, error) {
	if c == nil {
		return nil, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()

	cacheKey := repoPrefix
	if cacheKey == "" {
		cacheKey = rootPath
	}
	if cached, ok := c.cache[cacheKey]; ok {
		return cached, nil
	}
	collection, err := LoadContext(ctx, rootPath)
	if err != nil {
		return nil, err
	}
	c.cache[cacheKey] = collection
	return collection, nil
}

// FindForFile finds the tsalias Map applicable to a source file and returns the owning repo prefix.
func (c *Cache) FindForFile(srcFile, repoPrefix, rootPath string) (*Map, string) {
	if c == nil || srcFile == "" || rootPath == "" {
		return nil, ""
	}
	if repoPrefix == "" {
		collection := c.LoadCollection("", rootPath)
		if collection == nil {
			return nil, ""
		}
		return collection.FindForFile(srcFile), repoPrefix
	}
	if !strings.HasPrefix(srcFile, repoPrefix+"/") {
		return nil, repoPrefix
	}
	collection := c.LoadCollection(repoPrefix, rootPath)
	if collection == nil {
		return nil, repoPrefix
	}
	rel := strings.TrimPrefix(srcFile, repoPrefix+"/")
	return collection.FindForFile(path.Dir(rel)), repoPrefix
}

// Clear empties the cache, for use in tests and context rebuilds.
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	c.cache = make(map[string]*Collection)
}
