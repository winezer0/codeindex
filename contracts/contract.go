package contracts

// ContractType 用于标识契约对应的通信协议/交互类型
type ContractType string

const (
	ContractHTTP ContractType = "http" // HTTP REST 类接口契约
	ContractGRPC ContractType = "grpc" // gRPC RPC 服务契约
	// ContractThrift 对应 Apache Thrift IDL 定义的服务契约
	// 服务提供方契约来源于 .thrift 文件中 service { ... } 代码块；
	// 消费方契约依靠生成客户端代码特征识别（形如 New<Service>Client，和 gRPC 提取器识别逻辑通用）；
	// 契约匹配器做供需配对时，会将 grpc、thrift 归为同一大类 RPC 契约处理
	ContractThrift     ContractType = "thrift"
	ContractGraphQL    ContractType = "graphql"    // GraphQL 查询接口契约
	ContractTopic      ContractType = "topic"      // 消息队列 Topic 消息契约
	ContractWS         ContractType = "ws"         // WebSocket 长连接契约
	ContractEnv        ContractType = "env"        // 环境变量依赖契约
	ContractOpenAPI    ContractType = "openapi"    // OpenAPI 规范定义的接口契约
	ContractDependency ContractType = "dependency" // 第三方代码包依赖契约
	// ContractDI NestJS 风格依赖注入绑定契约
	// 由 TypeScript 提取器产出的 EdgeProvides / EdgeConsumes 关联边推导得到，对应 @Module 提供者与 @Inject 消费依赖；
	// 供需配对双方会持有相同 `di::<token>` 标识，可复用通用匹配器检测未匹配孤立契约
	ContractDI ContractType = "di"
)

// Role 标记代码符号是契约提供方还是消费调用方
type Role string

const (
	RoleProvider Role = "provider"
	RoleConsumer Role = "consumer"
)

// Contract 检测识别出的API契约（例如HTTP路由），挂载在代码图对应的符号节点上
type Contract struct {
	ID         string       `json:"id"`                    // 契约全局唯一标识，用于供需双方匹配配对
	Type       ContractType `json:"type"`                  // 契约通信类型
	Role       Role         `json:"role"`                  // 当前符号的角色：提供/消费
	SymbolID   string       `json:"symbol_id"`             // 关联的代码符号唯一ID
	FilePath   string       `json:"file_path"`             // 契约定义所在文件路径
	Line       int          `json:"line"`                  // 契约代码行号
	RepoPrefix string       `json:"repo_prefix,omitempty"` // 仓库隔离前缀

	// WorkspaceID 强隔离边界标识，契约匹配器配对约束：
	// 仅同一 (workspace, project) 二元组内的供需契约可匹配；跨工作空间契约永远无法配对
	// 为空时自动降级使用 RepoPrefix，默认一个仓库对应一个工作空间
	WorkspaceID string `json:"workspace_id,omitempty"`

	// ProjectID 工作空间内的软隔离子项目标识
	// 同一工作空间、不同子项目下的供需契约判定为孤立契约，不会互相配对
	// 为空时自动降级使用 RepoPrefix
	ProjectID  string         `json:"project_id,omitempty"`
	Meta       map[string]any `json:"meta,omitempty"` // 契约扩展元数据（路径参数、请求体结构Shape、注解等）
	Confidence float64        `json:"confidence"`     // 契约识别可信度分值
}

// EffectiveWorkspace 获取参与匹配边界校验的实际工作空间标识
// 优先级：WorkspaceID 有值则优先使用，无值则默认取仓库前缀 RepoPrefix（一仓库一工作空间）
// 业务代码统一调用该方法获取，避免多处重复处理空值判断逻辑
func (c Contract) EffectiveWorkspace() string {
	if c.WorkspaceID != "" {
		return c.WorkspaceID
	}
	return c.RepoPrefix
}

// EffectiveProject 获取实际项目隔离标识，逻辑与 EffectiveWorkspace 一致：优先 ProjectID，空则使用仓库前缀 RepoPrefix
func (c Contract) EffectiveProject() string {
	if c.ProjectID != "" {
		return c.ProjectID
	}
	return c.RepoPrefix
}
