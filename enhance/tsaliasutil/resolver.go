// Package tsaliasutil provides TypeScript path alias resolution utilities
// for the indexer. It wraps the semantic/tsalias package with caching and
// multi-repo support.
package tsaliasutil

import (
	"path"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/enhance/tsalias"
)

// Resolver handles TypeScript path alias resolution with global caching.
type Resolver struct {
	// Global cache for tsalias collections per repo prefix
	cache   map[string]*tsalias.Collection
	cacheMu sync.Mutex

	// Session cache for parsed TS imports
	srcCache   map[string]map[string]string
	srcCacheMu sync.Mutex

	importCache   map[string]bool
	importCacheMu sync.Mutex
}

// New creates a new tsalias resolver.
func New() *Resolver {
	return &Resolver{
		cache:       make(map[string]*tsalias.Collection),
		srcCache:    make(map[string]map[string]string),
		importCache: make(map[string]bool),
	}
}

// LoadCollection loads and caches the tsalias collection for a repo.
// Returns nil if no tsconfig.json/jsconfig.json is found.
func (r *Resolver) LoadCollection(repoPrefix, rootPath string) *tsalias.Collection {
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()

	cacheKey := repoPrefix
	if cacheKey == "" {
		cacheKey = rootPath
	}

	if c, ok := r.cache[cacheKey]; ok {
		return c
	}

	c := tsalias.Load(rootPath)
	r.cache[cacheKey] = c
	return c
}

// FindForFile finds the alias map for a source file.
// Returns the map and the repo prefix.
func (r *Resolver) FindForFile(srcFile, repoPrefix, rootPath string) (*tsalias.Map, string) {
	if srcFile == "" || rootPath == "" {
		return nil, ""
	}

	// Single repo mode
	if repoPrefix == "" {
		coll := r.LoadCollection("", rootPath)
		if coll == nil {
			return nil, ""
		}
		return coll.FindForFile(srcFile), repoPrefix
	}

	// Multi-repo mode: check if file belongs to this repo
	if !strings.HasPrefix(srcFile, repoPrefix+"/") {
		return nil, repoPrefix
	}

	coll := r.LoadCollection(repoPrefix, rootPath)
	if coll == nil {
		return nil, repoPrefix
	}

	rel := strings.TrimPrefix(srcFile, repoPrefix+"/")
	return coll.FindForFile(path.Dir(rel)), repoPrefix
}

// ResolveModulePath resolves a TypeScript module path to a file path.
// Returns empty string if resolution fails.
func (r *Resolver) ResolveModulePath(modulePath, srcDir string, aliasMap *tsalias.Map, repoPrefix string) string {
	if modulePath == "" {
		return ""
	}

	// Relative paths
	if strings.HasPrefix(modulePath, "./") || strings.HasPrefix(modulePath, "../") {
		joined := path.Clean(path.Join(srcDir, modulePath))
		if repoPrefix != "" {
			joined = path.Join(repoPrefix, joined)
		}
		return joined
	}

	// Bare module: try tsalias resolution
	if aliasMap == nil {
		return ""
	}

	repoRel := tsalias.Resolve(aliasMap, modulePath)
	if repoRel == "" {
		return ""
	}

	nodePath := repoRel
	if repoPrefix != "" {
		nodePath = path.Join(repoPrefix, repoRel)
	}
	return nodePath
}

// ClearCache clears all caches (for testing).
func (r *Resolver) ClearCache() {
	r.cacheMu.Lock()
	r.cache = make(map[string]*tsalias.Collection)
	r.cacheMu.Unlock()

	r.srcCacheMu.Lock()
	r.srcCache = make(map[string]map[string]string)
	r.srcCacheMu.Unlock()

	r.importCacheMu.Lock()
	r.importCache = make(map[string]bool)
	r.importCacheMu.Unlock()
}
