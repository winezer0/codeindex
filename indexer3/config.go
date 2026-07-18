package indexer3

// TransformRule 定义一条外部命令变换规则，在文件进入解析器之前对其字节内容进行处理。
type TransformRule struct {
	// Name 是规则的可读名称，仅用于日志记录。
	Name string
	// Glob 是匹配文件路径的 glob 模式（如 "**/*.proto"）。
	Glob string
	// Command 是要运行的外部命令（第一个元素为命令名，其余为参数）。
	// 命令从 stdin 读取文件内容，将变换后的内容写入 stdout。
	Command []string
	// Language 若非空，将匹配此规则的文件重新归类为指定语言。
	Language string
	// TimeoutSeconds 限制命令运行时间；0 表示使用默认超时（30 秒）。
	TimeoutSeconds int
}

// IndexConfig 是新 indexer 包的配置结构体（精简版）。
// 与参考版相比裁剪了 clones、npm alias、workspace membership 等配置项。
type IndexConfig struct {
	// MaxWorkers 是并发解析 worker 数量；0 表示使用 1 个 worker。
	MaxWorkers int
	// MaxFileSize 是单个文件的最大字节数，超过此限制的文件将被跳过。
	// 0 表示无限制。
	MaxFileSize int64
	// MaxExtractMillis 是单个文件解析的最大时间（毫秒），超时的文件将被跳过。
	// 0 表示无限制。
	MaxExtractMillis int64
	// ExcludePatterns 是要从索引中排除的 glob 模式列表（相对于仓库根目录）。
	ExcludePatterns []string
	// TransformRules 是内容变换规则列表，按声明顺序依次执行。
	TransformRules []TransformRule

	// RepoPrefix 是多仓库模式下的仓库前缀，单仓库模式留空。
	// 所有节点 ID 和文件路径将以此前缀开头。
	RepoPrefix string
	// WorkspaceID 是图的硬边界 slug，标识所属工作区。
	WorkspaceID string

	// EnableFuncShape 控制是否保留函数参数/泛型参数/闭包节点。
	EnableFuncShape bool
	// EnableTypeShape 控制是否保留类型别名/组合边。
	EnableTypeShape bool
	// EnableConstants 控制是否保留常量/枚举成员节点。
	EnableConstants bool
	// EnableConcurrency 控制是否保留并发边。
	EnableConcurrency bool
	// EnablePubSub 控制是否保留消息队列主题节点与相关边。
	EnablePubSub bool

	// CrashIsolation 控制是否将 tree-sitter 解析隔离到子进程。
	CrashIsolation bool
	// EnableLSP 控制是否启用 LSP 语言服务辅助解析。
	EnableLSP bool
	// DisableSemanticEnrichment 控制是否禁用 Phase 2 的语义增强总流程。
	// 该字段是向后兼容的负向总开关；开启后不调用 semanticMgr.EnrichAll，也不输出完成日志。
	DisableSemanticEnrichment bool
	// EnableSCIP 控制是否启用 SCIP 语义索引辅助解析。
	EnableSCIP bool
	// EnableContracts 控制是否提取 HTTP/gRPC 合约信息。
	EnableContracts bool
	// HTTPClientAliases 是自定义 HTTP 客户端函数别名列表。
	HTTPClientAliases []string
}

// DefaultConfig 返回一个开箱即用的默认配置。
func DefaultConfig() IndexConfig {
	return IndexConfig{
		MaxWorkers:                4,
		EnableFuncShape:           true,
		EnableTypeShape:           true,
		EnableConstants:           true,
		EnableConcurrency:         true,
		EnablePubSub:              true,
		CrashIsolation:            true,
		EnableLSP:                 true,
		DisableSemanticEnrichment: false,
		EnableSCIP:                true,
		EnableContracts:           true,
	}
}
