package graph_store

import (
	"iter"
	"sync"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// Store 统一持久化与查询后端接口
// 是项目其他模块与图谱数据交互的标准抽象层，当前唯一实现为内存版 *Graph。
// 后续计划新增：本地嵌入式磁盘数据库、远程网络客户端两种实现。
// 该接口作为分层边界，让上层业务代码完全无需感知底层存储类型，实现存储无感切换。
//
// 接口方法集完全对齐当前 *Graph 对外公开 API，保证接口落地后原有代码无需修改、直接编译运行。
// 补充设计说明：
//
//  1. 切片式查询方法（AllNodes / AllEdges / FindNodesByName 等）
//     会将结果完整加载到内存。该形式对内存存储友好；后续磁盘/远程存储实现时，
//     会配套新增迭代器版本，避免一次性加载海量数据造成内存压力。
//
//  2. 内存预估相关方法（RepoMemoryEstimate / AllRepoMemoryEstimates）
//     属于内存存储专属能力。磁盘、远程后端可返回可计算的参考值，调用方仅将结果作为参考依据。
//
//  3. ResolveMutex 解析互斥锁
//     返回存储后端持有的全局互斥锁。跨仓库、时序、外部解析器共用该锁，
//     保证**边关系修改**、增量索引重写操作串行执行，防止并发数据错乱。
//     所有存储后端都必须实现该协同锁机制：内存版复用图谱全局锁，磁盘后端单独配备专属写锁。
//     锁归属存储后端，调用方获取后**禁止擅自解锁**。
type Store interface {
	// ========== 数据写入 / 修改 相关方法 ==========

	// 新增单个节点
	AddNode(n *basetypes.Node)

	// 批量新增节点与边关系
	AddBatch(nodes []*basetypes.Node, edges []*basetypes.Edge)

	// 新增单个边关系
	AddEdge(e *basetypes.Edge)

	// 更新单条边的解析来源层级，返回是否发生实际变更
	SetEdgeProvenance(e *basetypes.Edge, newOrigin string) bool

	// 单条边重索引：目标节点发生变更时，同步更新索引
	ReindexEdge(e *basetypes.Edge, oldTo string)

	// 批量边重索引（单条操作的批量版本）
	// 磁盘后端可合并事务、降低单次调用开销；内存后端直接循环执行。
	// 解析器一轮会批量修改上万条边，磁盘后端必须依赖批量接口保证性能。
	// 调用规则：必须先修改 Edge 内部字段，再传入接口；接口读取修改后状态更新索引。
	ReindexEdges(batch []EdgeReindex)

	// 批量更新多条边的解析来源，返回实际发生变更的数量
	SetEdgeProvenanceBatch(batch []EdgeProvenanceUpdate) (changed int)

	// 删除指定来源、目标、类型的边关系，返回是否删除成功
	RemoveEdge(from, to string, kind basetypes.EdgeKind) bool

	// 按文件驱逐数据：清理该文件下所有节点与边，返回删除节点数、边数
	EvictFile(filePath string) (nodesRemoved, edgesRemoved int)

	// 按仓库驱逐数据：清空整个仓库所有数据，返回删除节点数、边数
	EvictRepo(repoPrefix string) (nodesRemoved, edgesRemoved int)

	// ========== 单点精准查询 ==========

	// 根据节点ID查询单个节点
	GetNode(id string) *basetypes.Node

	// 根据完整限定名查询节点
	GetNodeByQualName(qualName string) *basetypes.Node

	// 批量根据完整限定名查询节点，返回映射表（限定名 → 节点）
	// 优化导入解析场景：磁盘后端该字段无索引，单条查询性能差，批量查询可合并为一次扫描。
	GetNodesByQualNames(qualNames []string) map[string]*basetypes.Node

	// ========== 名称 / 命名空间 模糊/范围查询 ==========

	// 根据名称查找所有同名节点（全仓库）
	FindNodesByName(name string) []*basetypes.Node

	// 在指定仓库内，根据名称查找节点
	FindNodesByNameInRepo(name, repoPrefix string) []*basetypes.Node

	// 模糊匹配：查询名称包含指定子串的节点（大小写不敏感）
	// 过滤逻辑下推至存储层，避免全量加载再过滤；支持海量符号场景。
	// limit：结果集最大条数，传 0 表示不限制；返回顺序由存储实现决定，需有序结果请上层自行排序。
	FindNodesByNameContaining(substr string, limit int) []*basetypes.Node

	// 查询指定文件内的所有节点
	GetFileNodes(filePath string) []*basetypes.Node

	// 查询指定仓库内的所有节点
	GetRepoNodes(repoPrefix string) []*basetypes.Node

	// ========== 边关系 邻接查询（入边/出边） ==========

	// 查询指定节点的所有出边（当前节点主动引用/调用其他节点）
	GetOutEdges(nodeID string) []*basetypes.Edge

	// 查询指定节点的所有入边（其他节点引用/调用当前节点）
	GetInEdges(nodeID string) []*basetypes.Edge

	// 批量查询一组节点的所有入边，单次网络/存储交互完成，减少往返次数
	GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge

	// 批量查询一组节点的所有出边，优化批量遍历场景
	GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge

	// 查询指定仓库下所有边（以源节点所属仓库为准）
	// 等价于遍历仓库所有节点再取其出边，但封装为单次查询，大幅提升磁盘后端性能。
	// 仓库前缀为空时不返回任何数据；无所属仓库的节点无法通过该方法查询。
	GetRepoEdges(repoPrefix string) []*basetypes.Edge

	// ========== 全量批量读取 ==========

	// 获取全局所有节点
	AllNodes() []*basetypes.Node

	// 获取全局所有边
	AllEdges() []*basetypes.Edge

	// ========== 条件迭代查询（过滤下推，高性能） ==========
	// 替代传统「全量加载再遍历过滤」写法，将查询条件下沉到存储层执行。
	// 内存后端遍历内部分类桶；磁盘后端使用专属索引，仅加载符合条件数据。
	// 解析器每轮会多次全量遍历并丢弃99%以上数据，条件迭代接口可大幅缩减耗时。
	// 迭代器支持提前终止：消费方返回 false 时，迭代立即停止。

	// 按边类型迭代所有匹配的边
	EdgesByKind(kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge]

	// 按节点类型迭代所有匹配的节点
	NodesByKind(kind basetypes.NodeKind) iter.Seq[*basetypes.Node]

	// 迭代所有目标未解析的边（To 前缀为 unresolved::）
	// 解析器主循环核心接口，磁盘后端依靠索引范围扫描，无需遍历全量表。
	EdgesWithUnresolvedTarget() iter.Seq[*basetypes.Edge]

	// ========== 批量单点查询（高并发优化） ==========
	// 解析器会产生大量单条查询，磁盘后端单条查询延迟高。
	// 批量接口将大量单次请求合并，极大降低耗时。

	// 批量根据节点ID查询节点，返回映射（ID → 节点）
	// 不存在的ID自动省略，无空值；支持传入重复ID，结果自动去重。
	GetNodesByIDs(ids []string) map[string]*basetypes.Node

	// 批量根据名称查询节点，返回映射（名称 → 同名节点列表）
	// 无匹配名称自动省略，用于解析器批量预加载名称索引。
	FindNodesByNames(names []string) map[string][]*basetypes.Node

	// ========== 数量 & 统计信息 ==========

	// 获取全局节点总数
	NodeCount() int

	// 获取全局边总数
	EdgeCount() int

	// 获取全局图谱统计信息
	Stats() GraphStats

	// 获取所有仓库独立统计信息
	RepoStats() map[string]GraphStats

	// 获取所有仓库前缀列表
	RepoPrefixes() []string

	// ========== 解析溯源校验 ==========

	// 获取边标识版本号总数
	EdgeIdentityRevisions() int

	// 校验所有边标识数据完整性
	VerifyEdgeIdentities() error

	// ========== 内存占用预估（参考值，内存存储专属） ==========

	// 预估单个仓库内存占用
	RepoMemoryEstimate(repoPrefix string) estimate.RepoMemoryEstimate

	// 预估全仓库内存占用
	AllRepoMemoryEstimates() map[string]estimate.RepoMemoryEstimate

	// ========== 并发协同锁 ==========

	// 获取解析专用互斥锁，用于串行执行边修改、索引重写等操作
	ResolveMutex() *sync.Mutex
}
