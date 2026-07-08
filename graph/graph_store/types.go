package graph_store

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// GraphStats 图谱数据统计汇总结构体
// 用于存储代码图谱整体节点、边、类型、语言等维度的数量统计信息
type GraphStats struct {
	// 节点总数量
	TotalNodes int `json:"total_nodes"`
	// 关联边总数量
	TotalEdges int `json:"total_edges"`
	// 按关联边类型分组统计：key=边类型，value=对应数量
	ByKind map[string]int `json:"by_kind"`
	// 按编程语言分组统计：key=语言名称，value=对应数量
	ByLanguage map[string]int `json:"by_language"`
}

// ConstantValueRow 单条常量数据存储条目
// 记录常量节点ID、所属文件路径（支持按文件维度批量清理数据）以及常量字面内容
type ConstantValueRow struct {
	NodeID   string // 常量节点唯一标识
	FilePath string // 常量所在文件路径
	Value    string // 常量原始字面值
}

// RefFact 代码引用关系持久化数据项
// 存储一条完整的代码引用关联关系：由源节点 FromID 指向目标节点 ToID，同时记录解析来源层级。
// 数据按源码文件维度持久化，可追溯、可对比差异。
// 区别于普通代码图谱：本结构存储**已解析完成**的引用目标与五级来源信息；
// 存在多义引用时，将候选节点列表存入 Candidates，用于后续歧义辨析与数据审计。
type RefFact struct {
	RepoPrefix string   // 所属仓库前缀
	FromID     string   // 引用源节点ID
	ToID       string   // 被引用目标节点ID
	Kind       string   // 关联关系类型（调用、引用等）
	RefName    string   // 被引用符号原始名称
	Line       int      // 代码所在行号
	Origin     string   // 精准解析来源层级
	Tier       string   // 粗略来源分类标签
	Candidates []string // 歧义场景下的候选节点ID列表
	FilePath   string   // 所属源码文件路径（冗余字段，用于按文件快速检索）
	Lang       string   // 代码语言
}

// EdgeReindex 边关系重索引数据载体，用于 ReindexEdges 操作
// Edge：指向已完成修改的图谱边实例，需由存储层重新绑定索引
// OldTo：该边修改前的原始目标节点ID，存储层据此清理旧索引、写入新索引
type EdgeReindex struct {
	Edge  *basetypes.Edge // 已变更的图谱边对象
	OldTo string          // 边修改前的原目标节点ID
}

// EdgeProvenanceUpdate 边来源层级更新数据载体，用于批量更新边溯源信息
// Edge：待更新的图谱边对象，需升级其解析来源层级
// NewOrigin：目标新来源标识；仅当新值与原有存储值不一致时，才执行持久化更新并递增版本号
type EdgeProvenanceUpdate struct {
	Edge      *basetypes.Edge // 待更新的图谱边实例
	NewOrigin string          // 新的解析来源/层级标识
}

// ChurnEnrichment 节点代码变动增强信息
// 将原本存于节点元数据 meta 中的代码提交变动数据，拆分为此专用附属结构体
// 与 internal/churn 模块输出的 churn、churn_meta 数据结构一一对应
// 注：HeadSHA、Branch、ComputedAt 仅文件节点有效，代码符号节点该字段为空
type ChurnEnrichment struct {
	NodeID       string  // 节点唯一ID
	RepoPrefix   string  // 所属仓库前缀
	CommitCount  int     // 累计提交次数
	AgeDays      int     // 代码存在时长(天)
	ChurnRate    float64 // 代码变动率
	LastAuthor   string  // 最后提交人
	LastCommitAt string  // 最后提交时间，RFC3339 标准时间格式
	HeadSHA      string  // 仓库当前头部提交哈希
	Branch       string  // 所属分支
	ComputedAt   string  // 数据计算时间，RFC3339 标准时间格式
}

// CoverageEnrichment 节点代码覆盖率增强信息
// 将原存放于节点元数据 meta 中的覆盖率数据，拆分为此专用强类型附属结构体
type CoverageEnrichment struct {
	NodeID      string  // 节点唯一标识
	RepoPrefix  string  // 所属仓库前缀
	CoveragePct float64 // 代码覆盖率百分比
	NumStmt     int     // 总代码语句行数
	Hit         int     // 被测试覆盖的语句行数
}

// ReleaseEnrichment 文件节点版本发布增强信息
// 记录文件首次出现的版本标签，由原节点元数据拆分而来
type ReleaseEnrichment struct {
	NodeID     string // 节点唯一ID
	RepoPrefix string // 所属仓库前缀
	AddedIn    string // 文件首次引入的版本/标签
}

// BlameEnrichment 节点代码行归属增强信息
// 存储代码最新提交人相关数据，由原节点元数据拆分而来
// 时间戳为 Unix 时间戳，单位：秒
type BlameEnrichment struct {
	NodeID     string // 节点唯一ID
	RepoPrefix string // 所属仓库前缀
	Commit     string // 对应提交哈希
	Email      string // 提交人邮箱
	Timestamp  int64  // 最后提交时间（Unix 秒级时间戳）
}
