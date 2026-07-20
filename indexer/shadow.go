package indexer

import (
	"fmt"
	"os"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"go.uber.org/zap"

	"github.com/winezer0/parser/basetypes"
)

// shadowMaxFileCountDefault 是触发内存影子图交换的默认最大文件数量阈值。
// 超过此阈值时，索引器直接在磁盘存储上操作，避免内存占用过高。
// 可通过环境变量 GORTEX_SHADOW_MAX_FILES 覆盖。
const shadowMaxFileCountDefault = 500_000

// shadowMaxFileCount 返回影子图的最大文件数量阈值。
// 先检查环境变量 GORTEX_SHADOW_MAX_FILES，若未设置则返回默认值。
func shadowMaxFileCount() int {
	if s := os.Getenv("GORTEX_SHADOW_MAX_FILES"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return n
		}
	}
	return shadowMaxFileCountDefault
}

// shadowSwapResult 是 maybeShadowSwap 的返回值，封装影子图切换状态。
type shadowSwapResult struct {
	// active 表示影子图交换是否发生
	active bool
	// shadow 是纯内存影子图（仅当 active=true 时有效）
	shadow *graph_memory.Graph
	// disk 是原磁盘目标存储（仅当 active=true 时有效）
	disk graph_store.Store
	// bulkLoader 是 disk 的 BulkLoader 接口（仅当 active=true 时有效）
	bulkLoader graph_store.BulkLoader
}

// maybeShadowSwap 在满足条件时执行冷启动影子图交换：
// 将 idx.graph 替换为纯内存图，后续所有解析/解析器操作在内存中执行（纳秒级延迟）。
// IndexCtx 结束时，通过 drainShadow 将内存图 BulkLoad 到磁盘存储。
//
// 触发条件（三个条件同时满足）：
//  1. 磁盘存储实现了 BulkLoader 接口
//  2. 这是当前 Indexer 实例的第一次全量索引（indexCount==0）
//  3. 文件数量不超过 shadowMaxFileCount() 阈值
//
// 返回 shadowSwapResult.active=false 时，调用方无需做任何清理。
// 返回 active=true 时，调用方有责任在 IndexCtx 返回前（无论是否出错）调用 restoreShadow 或 drainShadow。
func (idx *Indexer) maybeShadowSwap(fileCount int) shadowSwapResult {
	repoPrefix := idx.prectx.Repo.RepoPrefix
	bl, blOK := idx.graph.(graph_store.BulkLoader)
	firstIndex := idx.indexCount.Load() == 0
	belowMax := fileCount <= shadowMaxFileCount()

	idx.logger.Info("indexer: shadow-swap decision",
		zap.String("repo", repoPrefix),
		zap.Bool("bulk_loader", blOK),
		zap.Bool("first_index", firstIndex),
		zap.Int("files", fileCount),
		zap.Int("shadow_max_files", shadowMaxFileCount()),
		zap.Bool("below_shadow_max", belowMax),
		zap.Bool("shadow_taken", blOK && firstIndex && belowMax),
	)

	if !blOK || !firstIndex || !belowMax {
		return shadowSwapResult{}
	}

	// 热重启安全：驱逐该 repo 的旧数据，确保 BulkLoad INSERT-only 路径不会冲突。
	if idx.graph.NodeCount() > 0 {
		if n, e := idx.graph.EvictRepo(repoPrefix); n > 0 || e > 0 {
			idx.logger.Info("indexer: evicted stale repo rows before bulk reload (warm restart)",
				zap.String("repo", repoPrefix),
				zap.Int("nodes", n), zap.Int("edges", e))
		}
	}

	idx.indexCount.Add(1)
	diskStore := idx.graph
	shadow := graph_memory.New()

	// 切换 idx.graph 指向内存影子图
	idx.graph = shadow

	// 切换 resolver 也指向影子图（否则 ResolveAll 读空磁盘图，跳过所有解析 pass）
	if idx.resolver != nil {
		idx.resolver.SetGraph(shadow)
	}

	// 注意：bulkVectorSink 已移除（向量嵌入功能已裁剪）

	return shadowSwapResult{
		active:     true,
		shadow:     shadow,
		disk:       diskStore,
		bulkLoader: bl,
	}
}

// restoreShadow 在发生错误时恢复 idx.graph 到原磁盘存储，不执行 BulkLoad。
// 磁盘存储保持为空（干净状态），而非记录部分数据。
func (idx *Indexer) restoreShadow(res shadowSwapResult) {
	if !res.active {
		return
	}
	idx.graph = res.disk
	// 注意：bulkVectorSink 已移除
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.disk)
	}
}

// drainShadow 将内存影子图通过 BulkLoad 写入磁盘存储。
// 分批（100k 条/批）从影子图提取节点和边，避免峰值内存过高。
// 成功后恢复 idx.graph 到磁盘存储，并清理 bulkVectorSink。
// 若 BulkLoad 失败，返回错误；调用方应将此错误作为 IndexCtx 的返回错误。
func (idx *Indexer) drainShadow(res shadowSwapResult) error {
	if !res.active {
		return nil
	}
	repoPrefix := idx.prectx.Repo.RepoPrefix

	const chunkSize = 100_000

	idx.logger.Info("indexer: drain start (shadow → disk)",
		zap.String("repo", repoPrefix),
		zap.Int("shadow_nodes", res.shadow.NodeCount()),
		zap.Int("shadow_edges", res.shadow.EdgeCount()),
	)

	res.bulkLoader.BeginBulkLoad()

	// 批量迁移节点
	nodeBuf := make([]*basetypes.Node, 0, chunkSize)
	for n := range res.shadow.DrainNodes() {
		nodeBuf = append(nodeBuf, n)
		if len(nodeBuf) >= chunkSize {
			if err := flushNodeBatch(res.disk, nodeBuf); err != nil {
				return fmt.Errorf("indexer: drain nodes: %w", err)
			}
			nodeBuf = nodeBuf[:0]
		}
	}
	if len(nodeBuf) > 0 {
		if err := flushNodeBatch(res.disk, nodeBuf); err != nil {
			return fmt.Errorf("indexer: drain nodes (final): %w", err)
		}
	}

	// 批量迁移边
	edgeBuf := make([]*basetypes.Edge, 0, chunkSize)
	for e := range res.shadow.DrainEdges() {
		edgeBuf = append(edgeBuf, e)
		if len(edgeBuf) >= chunkSize {
			if err := flushEdgeBatch(res.disk, edgeBuf); err != nil {
				return fmt.Errorf("indexer: drain edges: %w", err)
			}
			edgeBuf = edgeBuf[:0]
		}
	}
	if len(edgeBuf) > 0 {
		if err := flushEdgeBatch(res.disk, edgeBuf); err != nil {
			return fmt.Errorf("indexer: drain edges (final): %w", err)
		}
	}

	if ferr := res.bulkLoader.FlushBulk(); ferr != nil {
		return fmt.Errorf("indexer: FlushBulk: %w", ferr)
	}

	idx.logger.Info("indexer: drain complete",
		zap.String("repo", repoPrefix),
	)

	// 恢复 idx.graph 到磁盘存储
	idx.graph = res.disk
	// 注意：bulkVectorSink 已移除
	if idx.resolver != nil {
		idx.resolver.SetGraph(res.disk)
	}
	return nil
}

// flushNodeBatch 将节点切片通过 AddBatch 写入存储。
func flushNodeBatch(g graph_store.Store, buf []*basetypes.Node) error {
	g.AddBatch(buf, nil)
	return nil
}

// flushEdgeBatch 将边切片通过 AddBatch 写入存储。
func flushEdgeBatch(g graph_store.Store, buf []*basetypes.Edge) error {
	g.AddBatch(nil, buf)
	return nil
}
