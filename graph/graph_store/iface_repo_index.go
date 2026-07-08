package graph_store

// RepoIndexState 仓库维度索引新鲜度溯源记录，在全量/增量索引完成后持久化保存
// 包含：当前图数据对应的Git提交版本、索引执行时工作区是否存在未提交变更、
// 用于判断是否可跳过全量扫描的Merkle工作区指纹、用于校验索引完整性的节点/边总数、
// 生成当前图数据所用各语言提取器版本的JSON映射。
//
// 该结构体是新鲜度校验层的仓库侧存储载体；单文件侧的新鲜度信息保存在Merkle叶子哈希（加盐文件内容哈希）与文件修改时间账本中。
type RepoIndexState struct {
	RepoPrefix        string // 仓库隔离前缀，区分多仓库
	IndexedSHA        string // 索引时对应的Git Commit SHA
	Dirty             bool   // 索引执行时工作区是否存在未提交修改
	IndexedAt         int64  // 索引完成时间戳，Unix秒级时间
	WorkspaceFP       string // 索引时刻的工作区Merkle根指纹
	NodeCount         int    // 当前仓库图内节点总数量
	EdgeCount         int    // 当前仓库图内关联边总数量
	ExtractorVersions string // JSON序列化字符串，存储各语言提取器版本映射
}

// RepoIndexStateWriter 仓库索引状态写入接口，负责持久化单仓库的索引新鲜度信息
// 不支持持久化状态的存储后端无需实现该接口；索引器会通过类型断言判断，未实现则直接跳过写入，逻辑与文件修改时间账本保持一致。
type RepoIndexStateWriter interface {
	SetRepoIndexState(state RepoIndexState) error
}

// RepoIndexStateReader 仓库索引状态读取接口，读取指定仓库的索引新鲜度记录
// 返回布尔值标识是否存在历史记录：false代表该仓库从未执行索引或在该功能上线前完成索引，调用方将其视为“新鲜度未知”，不会阻塞索引流程。
type RepoIndexStateReader interface {
	GetRepoIndexState(repoPrefix string) (RepoIndexState, bool, error)
}

// DBStatReporter 可选扩展能力接口，用于查询底层数据库文件与预写日志(WAL)的磁盘占用字节大小
// 指标会暴露在服务健康检查接口中，便于观测WAL日志无限膨胀的问题；内存型存储后端无需实现该接口。
type DBStatReporter interface {
	DBStats() (dbBytes, walBytes int64)
}
