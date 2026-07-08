package graph_store

// CloneShingleWriter 符号分片指纹写入接口（可选扩展能力）
// 存储每个函数/方法节点对应的 MinHash 分片指纹数组，以节点ID作为唯一索引。
// 将该数据与图谱共用同一存储后端，服务重启后可直接从持久化快照重建克隆检测统计结构，
// 无需重新解析代码、也无需维护多套独立存储，保证数据一致性。
// 该能力与文件修改时间写入接口 FileMtimeWriter 配套使用。
//
// 参数说明：
// repoPrefix：仓库前缀标识，单仓库部署场景允许为空；空数据输入不执行任何操作。
// DeleteCloneShingles：批量删除指定节点ID的指纹数据，用于节点驱逐、重建索引场景，
// 确保持久化数据与内存图谱实时状态保持一致，空节点列表则直接返回。
type CloneShingleWriter interface {
	// 批量写入符号分片指纹数据
	BulkSetCloneShingles(repoPrefix string, rows map[string][]uint64) error
	// 批量删除指定节点的分片指纹数据
	DeleteCloneShingles(nodeIDs []string) error
}

// CloneShingleReader 符号分片指纹读取接口，与 CloneShingleWriter 成对配套使用
// 根据仓库前缀读取该仓库下所有节点的分片指纹集合，返回全新映射表；无数据则返回 nil
// 服务热启动时通过该接口加载持久化指纹数据，直接恢复克隆检测能力，
// 无需重新解析代码、计算特征指纹，大幅缩短启动预热耗时
type CloneShingleReader interface {
	// 加载指定仓库前缀下的全部符号分片指纹数据
	LoadCloneShingles(repoPrefix string) (map[string][]uint64, error)
}

// ChurnEnrichmentWriter 代码变动增强数据写入接口（可选扩展能力）
// 将代码提交变动数据独立持久化至专用附属存储，不再存入节点通用元数据。
// 若存储后端未实现此接口，系统会降级使用旧方案，将数据写入 Node.Meta 兼容兜底。
type ChurnEnrichmentWriter interface {
	// 批量写入指定仓库的代码变动增强数据
	BulkSetChurn(repoPrefix string, rows []ChurnEnrichment) error
	// 按节点ID批量删除对应代码变动数据
	DeleteChurn(nodeIDs []string) error
}

// ChurnEnrichmentReader 代码变动增强数据读取接口（对应写入接口 ChurnEnrichmentWriter）
// ChurnRows：查询指定仓库前缀下全部代码变动数据
// 仓库前缀传空字符串时，返回全仓库所有数据，用于跨仓库全局统计，由上层业务再做节点过滤
type ChurnEnrichmentReader interface {
	ChurnRows(repoPrefix string) []ChurnEnrichment
}

// CoverageEnrichmentWriter 代码覆盖率增强数据写入接口
// 采用独立强类型附属存储管理覆盖率数据，为可选能力
// 存储后端未实现该接口时，自动降级将数据写入节点原生元数据 Meta
type CoverageEnrichmentWriter interface {
	// 批量写入指定仓库的覆盖率数据
	BulkSetCoverage(repoPrefix string, rows []CoverageEnrichment) error
	// 按节点ID批量删除对应覆盖率数据
	DeleteCoverage(nodeIDs []string) error
}

// CoverageEnrichmentReader 代码覆盖率增强数据读取接口
// 查询指定仓库的覆盖率数据；仓库前缀传空时，返回全仓库所有数据
type CoverageEnrichmentReader interface {
	CoverageRows(repoPrefix string) []CoverageEnrichment
}

// ReleaseEnrichmentWriter 版本发布增强数据写入接口
// 使用独立强类型附属存储管理版本发布相关数据
type ReleaseEnrichmentWriter interface {
	// 批量写入指定仓库的版本发布数据
	BulkSetReleases(repoPrefix string, rows []ReleaseEnrichment) error
	// 按节点ID批量删除版本发布数据
	DeleteReleases(nodeIDs []string) error
}

// ReleaseEnrichmentReader 版本发布增强数据读取接口
// 查询对应仓库的版本发布数据；仓库前缀传空则返回全仓库所有数据
type ReleaseEnrichmentReader interface {
	ReleaseRows(repoPrefix string) []ReleaseEnrichment
}

// BlameEnrichmentWriter 代码行归属/责任人增强数据写入接口
// 将代码行提交归属信息存储至独立强类型附属结构体，脱离原生节点元数据
type BlameEnrichmentWriter interface {
	// 批量写入指定仓库的代码行归属数据
	BulkSetBlame(repoPrefix string, rows []BlameEnrichment) error
	// 根据节点ID批量删除对应归属数据
	DeleteBlame(nodeIDs []string) error
}

// BlameEnrichmentReader 代码行归属信息读取接口
// 读取指定仓库的行归属数据；仓库前缀传空字符串时，返回全仓库所有数据
type BlameEnrichmentReader interface {
	BlameRows(repoPrefix string) []BlameEnrichment
}

// ConstantValueWriter 常量值数据写入接口（可选扩展能力）
// 专门持久化常量类型节点的字面量（字符串/数字），以节点ID作为索引独立存储。
// 区别于传统 gob 编码的通用元数据：元数据无法建立索引、每次加载都需要解码，性能较差。
// 解析器可通过该接口快速读取常量真实值，实现跨文件常量引用解析。
// 该接口能力与符号指纹写入接口 CloneShingleWriter 设计思路一致。
//
// rows：以常量节点ID为标识，存储对应字面文本内容；空入参不执行任何操作。
// DeleteConstantValuesByFiles：按文件批量删除常量数据，用于文件重索引、数据驱逐场景，
// 确保持久化数据与内存图谱实时状态同步。
type ConstantValueWriter interface {
	// 批量写入指定仓库的常量数据
	BulkSetConstantValues(repoPrefix string, rows []ConstantValueRow) error
	// 按文件路径批量删除对应常量数据
	DeleteConstantValuesByFiles(repoPrefix string, files []string) error
}

// ConstantValueReader 常量值数据读取接口，对应 ConstantValueWriter 读能力
// 根据传入节点ID列表查询对应常量值，返回全新映射表（节点ID → 常量文本值）
// 无匹配数据的节点ID会自动过滤；传入空/空列表，直接返回空映射表
type ConstantValueReader interface {
	ConstantValuesByNodeIDs(nodeIDs []string) (map[string]string, error)
}
