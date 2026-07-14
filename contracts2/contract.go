// Package contracts2 提供 API 契约提取与匹配功能。
//
// 三层架构：
//   Layer 1 — 检测（codescan/ cfgscan）：单文件源码/配置 regex 检测 → []Contract
//   Layer 2 — 合成（synthesize.go parser_bridge.go）：parser Event 节点 → KindContract 写入 graph
//   Layer 3 — 匹配（matcher.go wrapper/ routeprefix/）：跨文件 provider↔consumer 配对 + 后处理
//
// 子包说明：
//   http/ grpc/ graphql/ handlerbind/ thrift/      — codescan: 源码 regex 检测
//   openapi/ gomod/ drupal/ play/ filebased/       — cfgscan: 配置/IDL 文件检测
//   wrapper/ routeprefix/ routeguard/ binding/ endpoint/ — matching: 跨文件处理
package contracts2

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// ContractType 标识契约对应的通信协议/交互类型。
type ContractType string

const (
	ContractHTTP      ContractType = "http"
	ContractGRPC      ContractType = "grpc"
	ContractThrift    ContractType = "thrift"
	ContractGraphQL   ContractType = "graphql"
	ContractTopic     ContractType = "topic"
	ContractWS        ContractType = "ws"
	ContractEnv       ContractType = "env"
	ContractOpenAPI   ContractType = "openapi"
	ContractDependency ContractType = "dependency"
	ContractDI        ContractType = "di"
)

// Role 标记代码符号是契约提供方还是消费调用方。
type Role string

const (
	RoleProvider Role = "provider"
	RoleConsumer Role = "consumer"
)

// Contract 是检测识别出的 API 契约。
type Contract struct {
	ID         string       `json:"id"`                    // 契约全局唯一标识（统一 ToNode 格式）
	Type       ContractType `json:"type"`                  // 契约通信类型
	Role       Role         `json:"role"`                  // 当前符号的角色：提供/消费
	SymbolID   string       `json:"symbol_id"`             // 关联的代码符号唯一 ID
	FilePath   string       `json:"file_path"`             // 契约定义所在文件路径
	Line       int          `json:"line"`                  // 契约代码行号
	RepoPrefix string       `json:"repo_prefix,omitempty"` // 仓库隔离前缀
	WorkspaceID string      `json:"workspace_id,omitempty"` // 工作空间隔离标识（硬边界）
	ProjectID   string      `json:"project_id,omitempty"`   // 项目隔离标识（软边界，同 workspace 下的子项目）
	PkgName     string      `json:"pkg_name,omitempty"`     // 包名/模块路径
	Meta        map[string]any `json:"meta,omitempty"`     // 契约扩展元数据
	Confidence  float64     `json:"confidence"`            // 契约识别可信度分值
}

// EffectiveWorkspace 获取参与匹配边界校验的实际工作空间标识。
func (c Contract) EffectiveWorkspace() string {
	if c.WorkspaceID != "" {
		return c.WorkspaceID
	}
	return c.RepoPrefix
}

// EffectiveProject 获取参与匹配边界校验的实际项目标识。
func (c Contract) EffectiveProject() string {
	if c.ProjectID != "" {
		return c.ProjectID
	}
	return c.PkgName
}

// Extractor 定义契约提取器的统一接口。
type Extractor interface {
	// Extract 扫描单个文件的源码并返回发现的契约。
	// store 提供图中所有节点和边的查询能力，filePath 是当前扫描的文件路径。
	Extract(filePath string, src []byte, store memstore.Store) []Contract

	// SupportedLanguages 返回此提取器支持的语言集合。
	SupportedLanguages() []string
}

// MakeContractID 生成统一格式的契约 ID。
// 所有契约提取器统一调用此函数生成 ID。
func MakeContractID(source ContractType, name, method, typeName, pkg string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindContract,
		Name:       name,
		Method:     method,
		TypeName:   typeName,
		PkgName:    pkg,
		Source:     string(source),
		IsResolved: true,
	}.EncodeToNode()
}

// MakeHTTPContractID 使用 canonical 路径参数格式生成 HTTP 契约 ID。
// 与 parser 层的 NormalizeRoutePath + BuildContractID 保持输出一致。
// 路径参数会被规范化为 {p1}, {p2}... 并返回原始参数名列表。
func MakeHTTPContractID(method, rawPath string) (contractID string, canonicalPath string, paramNames []string) {
	canonicalPath, paramNames = basetypes.NormalizeRoutePath(rawPath)
	contractID = basetypes.BuildContractID("http", method, canonicalPath)
	return
}
