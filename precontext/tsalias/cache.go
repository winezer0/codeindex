// Package tsaliascache 缓存仓库级 TypeScript 路径别名上下文。
package tsalias

import (
	"path"
	"strings"
	"sync"
)

// Cache 管理 repo prefix 到 tsalias Collection 的只读缓存。
type Cache struct {
	cache   map[string]*Collection
	cacheMu sync.Mutex
}

// New 创建空的 TypeScript 路径别名上下文缓存。
func New() *Cache {
	return &Cache{cache: make(map[string]*Collection)}
}

// LoadCollection 加载并缓存仓库的 tsalias 集合。
func (c *Cache) LoadCollection(repoPrefix, rootPath string) *Collection {
	if c == nil {
		return nil
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()

	cacheKey := repoPrefix
	if cacheKey == "" {
		cacheKey = rootPath
	}
	if cached, ok := c.cache[cacheKey]; ok {
		return cached
	}
	collection := Load(rootPath)
	c.cache[cacheKey] = collection
	return collection
}

// FindForFile 查找源文件适用的 tsalias Map，并返回所属 repo prefix。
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

// Clear 清空缓存，供测试和重建上下文时使用。
func (c *Cache) Clear() {
	if c == nil {
		return
	}
	c.cacheMu.Lock()
	defer c.cacheMu.Unlock()
	c.cache = make(map[string]*Collection)
}
