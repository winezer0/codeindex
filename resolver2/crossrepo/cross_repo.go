package crossrepo

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"go.uber.org/zap"
)

// ResolveAll 解析图中所有未解析的边：先尝试同仓库匹配，再进行跨仓库搜索。
// 对跨仓库匹配，将 Edge.CrossRepo 置为 true。
func ResolveAll(cr *CrossRepoResolver) *CrossRepoStats {
	cr.Mu.Lock()
	defer cr.Mu.Unlock()

	buildDirIndexes(cr)
	defer clearDirIndexes(cr)
	buildDepModuleIndex(cr)
	defer clearDepModuleIndex(cr)
	buildReachableReposIndex(cr)
	defer clearReachableReposIndex(cr)

	stats := &CrossRepoStats{ByRepo: make(map[string]int)}

	var pending []*basetypes.Edge
	for e := range cr.Graph.EdgesWithUnresolvedTarget() {
		pending = append(pending, e)
	}
	WarmLookupCache(cr, pending)
	defer ClearLookupCache(cr)

	passStart := time.Now()
	cr.Logger.Info("cross-repo resolve: pass start", zap.Int("pending", len(pending)))
	var processed atomic.Int64
	progressDone := make(chan struct{})
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-progressDone:
				return
			case <-t.C:
				cr.Logger.Info("cross-repo resolve: compute progress",
					zap.Int64("processed", processed.Load()),
					zap.Int("pending", len(pending)),
					zap.Duration("elapsed", time.Since(passStart)))
			}
		}
	}()

	workers := runtime.NumCPU()
	if workers > len(pending) {
		workers = len(pending)
	}
	if workers < 1 {
		workers = 1
	}
	perWorkerBatch := make([][]graph_store.EdgeReindex, workers)
	perWorkerStats := make([]*CrossRepoStats, workers)
	var wg sync.WaitGroup
	chunk := (len(pending) + workers - 1) / workers
	for w := 0; w < workers; w++ {
		start := w * chunk
		end := start + chunk
		if end > len(pending) {
			end = len(pending)
		}
		if start >= end {
			continue
		}
		wg.Add(1)
		go func(idx int, slice []*basetypes.Edge) {
			defer wg.Done()
			ws := &CrossRepoStats{ByRepo: make(map[string]int)}
			var batch []graph_store.EdgeReindex
			for _, e := range slice {
				resolveEdge(cr, e, ws, &batch)
				processed.Add(1)
			}
			perWorkerStats[idx] = ws
			perWorkerBatch[idx] = batch
		}(w, pending[start:end])
	}
	wg.Wait()
	close(progressDone)

	var reindexBatch []graph_store.EdgeReindex
	for i := range perWorkerBatch {
		reindexBatch = append(reindexBatch, perWorkerBatch[i]...)
	}
	for _, ws := range perWorkerStats {
		if ws == nil {
			continue
		}
		stats.Resolved += ws.Resolved
		stats.Unresolved += ws.Unresolved
		stats.CrossRepoEdges += ws.CrossRepoEdges
		for repo, n := range ws.ByRepo {
			stats.ByRepo[repo] += n
		}
	}
	cr.Logger.Info("cross-repo resolve: compute done",
		zap.Int("pending", len(pending)),
		zap.Int("reindex_batch", len(reindexBatch)),
		zap.Int("workers", workers),
		zap.Duration("elapsed", time.Since(passStart)))
	if len(reindexBatch) > 0 {
		applyStart := time.Now()
		cr.Graph.ReindexEdges(reindexBatch)
		cr.Logger.Info("cross-repo resolve: apply done",
			zap.Int("edges", len(reindexBatch)),
			zap.Duration("elapsed", time.Since(applyStart)))
	}
	DetectCrossRepoEdges(cr.Graph)
	return stats
}

// ResolveForRepo 仅解析源自指定仓库内节点的未解析边。
func ResolveForRepo(cr *CrossRepoResolver, repoPrefix string) *CrossRepoStats {
	cr.Mu.Lock()
	defer cr.Mu.Unlock()
	return resolveScopedLocked(cr, cr.Graph.GetRepoEdges(repoPrefix))
}

// ResolveForFile 是 watcher 的快速路径：仅重新解析变更文件的出向边。
// relPath 必须是仓库相对的图键。
func ResolveForFile(cr *CrossRepoResolver, repoPrefix, relPath string) *CrossRepoStats {
	cr.Mu.Lock()
	defer cr.Mu.Unlock()
	nodes := cr.Graph.GetFileNodes(relPath)
	if len(nodes) == 0 {
		return &CrossRepoStats{ByRepo: make(map[string]int)}
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil {
			ids = append(ids, n.ID)
		}
	}
	var edges []*basetypes.Edge
	for _, es := range cr.Graph.GetOutEdgesByNodeIDs(ids) {
		edges = append(edges, es...)
	}
	return resolveScopedLocked(cr, edges)
}

// resolveScopedLocked 将 edges 中每条未解析目标的边抬升到其真实的跨仓库节点，
// 然后物化 cross_repo_* 平行边层。调用方持有 cr.Mu。
func resolveScopedLocked(cr *CrossRepoResolver, edges []*basetypes.Edge) *CrossRepoStats {
	buildDirIndexes(cr)
	defer clearDirIndexes(cr)
	buildDepModuleIndex(cr)
	defer clearDepModuleIndex(cr)
	buildReachableReposIndex(cr)
	defer clearReachableReposIndex(cr)

	stats := &CrossRepoStats{ByRepo: make(map[string]int)}
	var reindexBatch []graph_store.EdgeReindex
	for _, e := range edges {
		if e == nil || !strings.HasPrefix(e.To, unresolvedPrefix) {
			continue
		}
		resolveEdge(cr, e, stats, &reindexBatch)
	}
	if len(reindexBatch) > 0 {
		cr.Graph.ReindexEdges(reindexBatch)
	}
	DetectCrossRepoEdges(cr.Graph)
	return stats
}
