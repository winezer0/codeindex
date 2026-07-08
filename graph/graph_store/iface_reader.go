package graph_store

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// Reader 图数据只读接口契约
// 所有图数据消费方（查询引擎、MCP 工具、静态分析器、符号解析器等）均依赖此接口读取数据。
// *Graph 原生实现该接口；OverlaidView（叠加视图）则基于基础 Reader + 会话级临时覆盖层封装，
// 为编辑器缓冲区查询提供**非变更式影子视图**。
//
// 注意：增删节点/边、文件驱逐、边重建等**写操作方法**仅定义在 *Graph 上，不属于本只读接口。
// 只有索引器、解析器会执行数据修改；其余组件均走只读查询。
// 所有读取逻辑统一经由 Reader，可让上层调用无感切换底层原生视图与临时叠加视图。
//
// 后续若在 *Graph 新增读取方法，必须同步添加到此接口中；
// 保持接口与实现一致，才能保证上层工具同时兼容基础视图与叠加视图查询。
type Reader interface {
	// ------------- 节点身份查询 -------------
	// 根据节点唯一ID查询单个节点
	GetNode(id string) *basetypes.Node
	// 根据全限定名称查询节点
	GetNodeByQualName(qualName string) *basetypes.Node
	// 根据短名称精确匹配查询所有同名节点
	FindNodesByName(name string) []*basetypes.Node

	// FindNodesByNameContaining 模糊查询：名称包含指定子串（不区分大小写）
	// 磁盘后端可将过滤逻辑下推至存储层，仅返回匹配结果，避免全节点加载；
	// 旧方案先全量取出所有节点再内存过滤，数据量大时性能极差。
	// limit 限制返回条数，传 0 代表不限制。
	FindNodesByNameContaining(substr string, limit int) []*basetypes.Node

	// GetNodesByIDs 批量根据ID查询节点（GetNode 批量版本）
	// 磁盘后端可将 N 次单点查询合并为单次批量查询，对一次加载60+候选节点的检索热点路径至关重要；
	// 内存端仍循环调用单点查询，开销等价于手写循环。
	// 结果映射中自动剔除不存在的ID，无 nil 元素；输入重复ID会自动去重。
	GetNodesByIDs(ids []string) map[string]*basetypes.Node

	// ------------- 文件 / 仓库 范围查询 -------------
	// 查询单个文件内所有节点
	GetFileNodes(filePath string) []*basetypes.Node
	// 查询指定仓库下所有节点
	GetRepoNodes(repoPrefix string) []*basetypes.Node

	// ------------- 单节点出入边查询 -------------
	// 查询指定节点的所有出边
	GetOutEdges(nodeID string) []*basetypes.Edge
	// 查询指定节点的所有入边
	GetInEdges(nodeID string) []*basetypes.Edge

	// GetInEdgesByNodeIDs / GetOutEdgesByNodeIDs 批量查询节点入边、出边
	// 磁盘后端通过 IN 条件合并多次单节点查询，大幅减少网络/IO 往返；
	// 内存端等价于逐节点遍历，无额外并发优化。
	// 优化收益：检索场景将单次查询约150次往返降至4次以内。
	// 节点不存在时对应 value 为空切片，上层可直接遍历，无需额外判空。
	GetInEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge
	GetOutEdgesByNodeIDs(ids []string) map[string][]*basetypes.Edge

	// ------------- 全量遍历接口（供全局分析器使用） -------------
	// 获取全图所有节点
	AllNodes() []*basetypes.Node
	// 获取全图所有边
	AllEdges() []*basetypes.Edge

	// ------------- 统计与指标接口 -------------
	// 全图节点总数
	NodeCount() int
	// 全图边总数
	EdgeCount() int
	// EdgeIdentityRevisions 统计带溯源信息的边标识变更次数
	EdgeIdentityRevisions() int
	// 获取全图整体运行统计信息
	Stats() GraphStats
	// 按仓库维度分组获取各仓库统计信息
	RepoStats() map[string]GraphStats
}
