package graph_store

// RefFactsWriter 引用关系事实数据写入接口（可选扩展能力）
// 将单文件解析后的代码引用关系数据，独立持久化至专用附属数据表
// 设计思路与符号指纹、文件修改时间相关接口保持一致，空入参不执行操作
type RefFactsWriter interface {
	// 批量写入指定仓库下的代码引用关系数据
	BulkSetRefFacts(repoPrefix string, facts []RefFact) error
	// 按文件路径批量删除对应引用关系数据
	DeleteRefFactsByFiles(repoPrefix string, files []string) error
}

// RefFactsReader 代码引用关系数据读取接口，与 RefFactsWriter 配套使用
// 读取指定源码文件对应的持久化引用数据；文件列表为空时，读取该仓库全部数据，用于审计与差异对比
type RefFactsReader interface {
	// 按文件路径批量加载引用关系数据
	LoadRefFactsByFiles(repoPrefix string, files []string) ([]RefFact, error)

	// 反向查询：根据目标节点ID，查询所有指向该节点的引用数据，结果按源码文件路径分组
	// 作用：持久化查询「哪些文件引用了指定代码符号」
	// 场景说明：目标文件重新索引后，内存中实时入边关系会被清除，但本附属数据会保留；
	// 增量解析时可依靠该历史数据找回所有引用方文件。
	// 入参为空时，返回空映射（非 nil）
	LoadRefFactsByTargets(repoPrefix string, targetIDs []string) (map[string][]RefFact, error)
}
