package graph_memory

import (
	"sync"

	"github.com/winezer0/codeindex/graph/estimate"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// numShards 控制代码图谱的写入分片数量，用于分散写入压力
// 分片规则：通过 FNV 哈希算法将节点 ID 划分至不同分片，各分片拥有独立读写锁
// 优势：多索引线程并行写入不同节点时，不会竞争同一把锁，大幅提升并发性能
// 默认值 16 为最优配置：可在主流 8核/12核 机器上均衡负载；同时分片总数较少，
// 全量遍历类操作（查询所有节点、统计数据、仓库驱逐）执行开销更低
//
// 取舍说明：原图谱全局单锁，现拆分为 16 把独立锁。
// 跨分片操作（源节点与目标节点分属不同分片的加边操作、全量读取）会同时锁定多个分片。
// 为防止死锁，代码中**必须严格按照分片索引从小到大的顺序加锁**
const numShards = 16

// shardIdx 基于 FNV-1a 哈希算法计算 ID 对应的分片下标
// 手动实现哈希逻辑，避免标准库 fnv.New32a() 产生堆对象分配
// 该方法属于图谱最热执行路径（节点/边增删查均会调用），可显著降低冷启动索引阶段内存分配开销
func shardIdx(id string) int {
	var h uint32 = 2166136261
	for i := 0; i < len(id); i++ {
		h ^= uint32(id[i])
		h *= 16777619
	}
	return int(h % numShards)
}

// shard 表示图谱的一个数据分片。
// 每个分片负责：
// - 存储节点哈希归属的子集节点元数据
// - 源节点在本分片的出边
// - 目标节点在本分片的入边
// 分片内的二级索引（byName/byFile 等）仅包含本分片节点；
// 聚合类查询需遍历所有分片并合并结果。
//
// 所有切片类型的二级索引都配套一个“Idx”辅助索引，
// 用于记录条目 ID 在切片中的位置，强制保证两个核心不变量：
//
//  1. 幂等写入：AddNode/AddEdge 先查辅助索引，重复插入直接原地覆盖，
//     避免重启加载快照后重跑索引流程导致的数据翻倍问题（修复 B1）。
//
//  2. O(1) 删除（swap-with-last）：从大切片中删除节点时，
//     将末尾元素交换到待删位置再缩容，替代原 O(N) 扫描删除；
//     迭代顺序会变，但需要稳定序的场景（如快照编码）会提前排序。
type shard struct {
	mu       sync.RWMutex
	nodes    map[string]*basetypes.Node   // 节点ID → 节点元数据
	outEdges map[string][]*basetypes.Edge // 源节点ID → 出边列表
	inEdges  map[string][]*basetypes.Edge // 目标节点ID → 入边列表
	byFile   map[string][]*basetypes.Node // 文件路径 → 节点列表
	byName   map[string][]*basetypes.Node // 节点名称 → 节点列表
	byQual   map[string]*basetypes.Node   // 限定名 → 节点列表
	byRepo   map[string][]*basetypes.Node // 仓库前缀 → 本分片所属节点

	// 辅助位置索引：读逻辑不变（仍遍历切片），仅写逻辑依赖这些 map
	byFileIdx  map[string]map[string]int             // filePath → id → 索引位置
	byNameIdx  map[string]map[string]int             // name → id → 索引位置
	byRepoIdx  map[string]map[string]int             // repoPrefix → id → 索引位置
	outEdgeIdx map[string]map[basetypes.EdgeHash]int // fromID → 边哈希 → 索引位置
	inEdgeIdx  map[string]map[basetypes.EdgeHash]int // toID → 边哈希 → 索引位置

	// 原始边哈希备份：与 outEdges/inEdges 并行存储插入时的哈希。
	// 解决边重定向（修改 Edge.To）后，swap-with-last 时因实时哈希变更
	// 导致索引失效、越界 panic 的问题；删除/交换逻辑直接使用原始哈希。
	outEdgeKeys map[string][]basetypes.EdgeHash // fromID → 位置 → 原始边哈希
	inEdgeKeys  map[string][]basetypes.EdgeHash // toID → 位置 → 原始边哈希

	// 仓库级内存统计：在分片写锁内维护，避免全量遍历开销。
	// RepoMemoryEstimate 复杂度从 O(节点+边总数) 降为 O(分片数)。
	// 边内存归属源节点仓库，与旧版 AllEdges 统计口径一致。
	repoNodeBytes map[string]uint64 // 仓库前缀 → 节点字节数
	repoNodeCount map[string]int    // 仓库前缀 → 节点数量
	repoEdgeBytes map[string]uint64 // 仓库前缀 → 边字节数
	repoEdgeCount map[string]int    // 仓库前缀 → 边数量
}

func newShard() *shard {
	return &shard{
		nodes:         make(map[string]*basetypes.Node),
		outEdges:      make(map[string][]*basetypes.Edge),
		inEdges:       make(map[string][]*basetypes.Edge),
		byFile:        make(map[string][]*basetypes.Node),
		byName:        make(map[string][]*basetypes.Node),
		byQual:        make(map[string]*basetypes.Node),
		byRepo:        make(map[string][]*basetypes.Node),
		byFileIdx:     make(map[string]map[string]int),
		byNameIdx:     make(map[string]map[string]int),
		byRepoIdx:     make(map[string]map[string]int),
		outEdgeIdx:    make(map[string]map[basetypes.EdgeHash]int),
		inEdgeIdx:     make(map[string]map[basetypes.EdgeHash]int),
		outEdgeKeys:   make(map[string][]basetypes.EdgeHash),
		inEdgeKeys:    make(map[string][]basetypes.EdgeHash),
		repoNodeBytes: make(map[string]uint64),
		repoNodeCount: make(map[string]int),
		repoEdgeBytes: make(map[string]uint64),
		repoEdgeCount: make(map[string]int),
	}
}

// repoNodeAdd 将节点按所属仓库前缀完成统计登记
// 调用方必须先持有当前分片读写锁
// 无仓库前缀的节点（单仓库模式、虚拟合成节点）不执行统计，直接返回
func (s *shard) repoNodeAdd(n *basetypes.Node) {
	if n == nil || n.RepoPrefix == "" {
		return
	}
	// 累加节点占用字节数与节点总数
	s.repoNodeBytes[n.RepoPrefix] += estimate.NodeBytes(n)
	s.repoNodeCount[n.RepoPrefix]++
}

// repoNodeRemove 撤销节点的仓库统计信息，与 repoNodeAdd 成对使用
// 数值下溢时强制置零，避免无符号整型 uint64 出现数值回绕溢出
func (s *shard) repoNodeRemove(n *basetypes.Node) {
	if n == nil || n.RepoPrefix == "" {
		return
	}
	b := estimate.NodeBytes(n)
	if cur := s.repoNodeBytes[n.RepoPrefix]; cur >= b {
		s.repoNodeBytes[n.RepoPrefix] = cur - b
	} else {
		s.repoNodeBytes[n.RepoPrefix] = 0
	}
	if s.repoNodeCount[n.RepoPrefix] > 0 {
		s.repoNodeCount[n.RepoPrefix]--
	}
	if s.repoNodeBytes[n.RepoPrefix] == 0 && s.repoNodeCount[n.RepoPrefix] == 0 {
		delete(s.repoNodeBytes, n.RepoPrefix)
		delete(s.repoNodeCount, n.RepoPrefix)
	}
}

// repoEdgeAdd 按边的源节点所属仓库前缀，统计边占用内存与数量
// 直接使用插入时解析得到的源仓库前缀存储，后续修改目标节点、重新索引时
// 无需再次查询源节点信息，提升执行效率
func (s *shard) repoEdgeAdd(repoPrefix string, e *basetypes.Edge) {
	if repoPrefix == "" || e == nil {
		return
	}
	// 累加当前仓库的边占用字节数与边总数
	s.repoEdgeBytes[repoPrefix] += estimate.EdgeBytes(e)
	s.repoEdgeCount[repoPrefix]++
}

// repoEdgeRemove 撤销 repoEdgeAdd 的统计操作，成对使用
// 遵循与节点删除一致的归零保护规则，防止无符号整型数值下溢溢出
func (s *shard) repoEdgeRemove(repoPrefix string, e *basetypes.Edge) {
	if repoPrefix == "" || e == nil {
		return
	}

	b := estimate.EdgeBytes(e)
	// 扣除边占用字节，不足时强制置零，避免 uint64 溢出
	if cur := s.repoEdgeBytes[repoPrefix]; cur >= b {
		s.repoEdgeBytes[repoPrefix] = cur - b
	} else {
		s.repoEdgeBytes[repoPrefix] = 0
	}

	// 边计数递减，保证数值合法
	if s.repoEdgeCount[repoPrefix] > 0 {
		s.repoEdgeCount[repoPrefix]--
	}

	// 当前仓库边统计数据已清空，删除对应键释放内存
	if s.repoEdgeBytes[repoPrefix] == 0 && s.repoEdgeCount[repoPrefix] == 0 {
		delete(s.repoEdgeBytes, repoPrefix)
		delete(s.repoEdgeCount, repoPrefix)
	}
}
