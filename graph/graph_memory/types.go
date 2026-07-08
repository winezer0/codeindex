package graph_memory

import (
	"sync"
	"sync/atomic"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// Graph 线程安全的内存代码知识图谱
// 内部按节点ID哈希做数据分片，操作不同节点的写入任务可并行执行，提升并发能力
//
// resolveMu：图谱全局解析专用互斥锁，所有解析器共用此锁。
// 分片锁仅保护单分片内节点、边的常规读写；但全量/单文件解析操作会遍历所有分片，
// 并原地修改边的目标节点。多解析器并发操作同一条边会引发数据竞争，
// 因此通过该全局锁串行化解析流程，同时不影响普通分片读写操作。
type Graph struct {
	// 数据分片数组，分片数量由 numShards 控制
	shards [numShards]*shard
	// 解析操作全局互斥锁，用于避免多解析器并发引发数据竞争
	resolveMu sync.Mutex

	// edgeIdentityRevisions 边标识变更计数器
	// 统计逻辑主键（源/目标/类型/文件/行号）不变，但溯源标识 Origin 发生升级/回退的次数。
	// 两种场景会触发计数：显式调用 SetEdgeProvenance 原地修改溯源、重复添加同逻辑边并更新溯源。
	// 该计数器可用于行为审计，溯源变更必然会让数值递增。
	edgeIdentityRevisions atomic.Int64

	// edgeMutGen 边变更版本号
	// 新增边、删除边、重定向边（修改主键）时版本号自增；仅溯源 Origin 变更不触发递增。
	// 用于全量边查询缓存的有效性校验，避免重复生成海量边快照，优化查询性能。
	edgeMutGen atomic.Uint64

	// 全量边缓存读写锁、缓存数据、缓存版本号
	allEdgesCacheMu  sync.Mutex
	allEdgesCache    []*basetypes.Edge
	allEdgesCacheGen uint64

	// 符号分片特征数据（MinHash 指纹集合）
	// 按节点ID存储，关联所属仓库前缀，支持仓库维度数据重置。
	// 读写均做深拷贝，防止外部篡改内部数据；内存与磁盘存储结构保持一致。
	cloneShinglesMu sync.Mutex
	cloneShingles   map[string]cloneShingleEntry

	// 代码变动增强数据（内存缓存）
	churnEnrichMu sync.Mutex
	churnEnrich   map[string]graph_store.ChurnEnrichment

	// 覆盖率增强数据（内存缓存）
	coverageEnrichMu sync.Mutex
	coverageEnrich   map[string]graph_store.CoverageEnrichment

	// 版本/发布增强数据（内存缓存）
	releaseEnrichMu sync.Mutex
	releaseEnrich   map[string]graph_store.ReleaseEnrichment

	// 代码行归属/责任人增强数据（内存缓存）
	blameEnrichMu sync.Mutex
	blameEnrich   map[string]graph_store.BlameEnrichment

	// 常量值存储：记录常量类型节点的字面量、所属文件、仓库前缀
	// 支持按文件维度清理数据，独立锁保证并发安全
	constValuesMu sync.Mutex
	constValues   map[string]constValueEntry
}

// cloneShingleEntry 内存中符号分片指纹单条数据项
// 存储所属仓库前缀，以及经过深拷贝处理的分片指纹集合
type cloneShingleEntry struct {
	repoPrefix string   // 所属仓库前缀
	shingles   []uint64 // 符号 MinHash 分片指纹数组
}

// constValueEntry 内存中常量数据条目
// 记录常量所属仓库前缀、文件路径（支持按文件维度清理数据）以及常量字面量
type constValueEntry struct {
	repoPrefix string // 所属仓库前缀
	filePath   string // 所在文件路径
	value      string // 常量字面量值
}

// 编译期接口断言：校验内存图谱 Graph 完整实现 Store 主存储接口
// 若 Graph 结构体对应的方法签名、参数、返回值与接口定义不一致，编译阶段直接报错
// 提前暴露问题，避免后续切换其他存储实现时，在运行时出现接口不匹配故障
var _ graph_store.Store = (*Graph)(nil)

// 编译期断言：确保 *Graph 完整实现 Reader 接口
// 若后续接口新增方法、或 *Graph 对应方法签名不匹配，会在编译阶段直接报错，
// 避免问题扩散到远端调用处。
var _ graph_store.Reader = (*Graph)(nil)

// 编译期接口断言：校验内存图谱 Graph 完整实现各类符号/增强数据读写接口
// 保证功能一致性，让测试套件可对内存、磁盘两种存储后端复用同一套代码逻辑
var (
	_ graph_store.CloneShingleWriter       = (*Graph)(nil)
	_ graph_store.CloneShingleReader       = (*Graph)(nil)
	_ graph_store.ChurnEnrichmentWriter    = (*Graph)(nil)
	_ graph_store.ChurnEnrichmentReader    = (*Graph)(nil)
	_ graph_store.CoverageEnrichmentWriter = (*Graph)(nil)
	_ graph_store.CoverageEnrichmentReader = (*Graph)(nil)
	_ graph_store.ReleaseEnrichmentWriter  = (*Graph)(nil)
	_ graph_store.ReleaseEnrichmentReader  = (*Graph)(nil)
	_ graph_store.BlameEnrichmentWriter    = (*Graph)(nil)
	_ graph_store.BlameEnrichmentReader    = (*Graph)(nil)
	_ graph_store.ConstantValueWriter      = (*Graph)(nil)
	_ graph_store.ConstantValueReader      = (*Graph)(nil)
)
