package basetypes

import (
	"time"
)

type Node struct {
	ID        string   `json:"id"`
	Kind      NodeKind `json:"kind"`
	Name      string   `json:"name"`
	QualName  string   `json:"qual_name,omitempty"`
	FilePath  string   `json:"file_path"`
	StartLine int      `json:"start_line"`
	// EndLine 为 0 时省略该字段，文件类型节点无代码行范围
	EndLine    int            `json:"end_line,omitempty"`
	Language   string         `json:"language"`
	Meta       map[string]any `json:"meta,omitempty"`
	RepoPrefix string         `json:"repo_prefix,omitempty"`

	// fields as zero — warmup backfills these from config).
	// WorkspaceID 为图谱隔离标识。不同该值的节点不能匹配为契约提供方/消费方，
	// 图谱查询默认按该维度做隔离。
	// 系统预热时优先读取仓库 .gortex.yaml 中的 workspace 配置；
	// 未配置则使用仓库前缀向下兼容旧配置；
	// 仅在该字段出现前生成的快照数据为空，系统会在预热阶段根据配置自动补全。
	WorkspaceID string `json:"workspace_id,omitempty"`

	// ProjectID 是工作空间内的二级软隔离标识。默认一个仓库对应一个项目；
	// 单体多仓库可在 .gortex.yaml 中配置项目列表。
	// 契约匹配严格限定在同一组 (workspace_id, project_id) 内，
	// 跨项目的契约关系会失效。无匹配配置时，默认取值为仓库名称。
	ProjectID string `json:"project_id,omitempty"`

	// AbsoluteFilePath 对应文件在磁盘中的绝对路径。
	// 标准图谱节点中该字段为空，仅由 MCP 层在返回结果副本时填充，
	// 让编辑器、智能体可直接打开文件，无需拼接仓库前缀与文件相对路径。
	AbsoluteFilePath string `json:"absolute_file_path,omitempty"`

	// Origin 用于标记跨服务代理关联功能所生成的代理节点，
	// 代表当前节点仅是其他服务节点的替身。本地索引节点此字段为空；
	// 代理节点格式为 remote:<标识>。该字段仅在创建代理节点时赋值，
	// 只读数据分发不会在此记录来源信息。
	// 此类节点不会参与图谱统计、BM25 检索、集群分析及各类解析运算（可通过 IsProxyNode 判定）。
	Origin string `json:"origin,omitempty"`

	// Stub 标记远程占位节点，该节点的关联关系不会本地加载，
	// 而是通过 /v1/subgraph 接口延迟加载。此字段为 true 时，Origin 必定不为空。
	Stub bool `json:"stub,omitempty"`

	// FetchedAt 记录代理节点及其关联数据最后一次从远端拉取的时间，
	// 用于校验数据是否过期、更新远端同步时间。本地节点该字段值为 0。
	FetchedAt time.Time `json:"fetched_at,omitempty"`
}
