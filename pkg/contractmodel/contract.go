// Package model defines contract facts shared by separser and resolver.
package model

import (
	"sync"

	"github.com/winezer0/parser/basetypes"
)

// ContractType 表示契约协议或资源类型。
type ContractType string

const (
	ContractHTTP       ContractType = "http"
	ContractGRPC       ContractType = "grpc"
	ContractThrift     ContractType = "thrift"
	ContractGraphQL    ContractType = "graphql"
	ContractTopic      ContractType = "topic"
	ContractWS         ContractType = "ws"
	ContractEnv        ContractType = "env"
	ContractOpenAPI    ContractType = "openapi"
	ContractDependency ContractType = "dependency"
	ContractDI         ContractType = "di"
)

// Role 表示契约在调用关系中的角色。
type Role string

const (
	RoleProvider Role = "provider"
	RoleConsumer Role = "consumer"
)

// Contract 描述一个本地或跨文件的契约事实。
type Contract struct {
	ID          string         `json:"id"`
	NodeID      string         `json:"node_id,omitempty"`
	Type        ContractType   `json:"type"`
	Role        Role           `json:"role"`
	SymbolID    string         `json:"symbol_id"`
	FilePath    string         `json:"file_path"`
	Line        int            `json:"line"`
	RepoPrefix  string         `json:"repo_prefix,omitempty"`
	WorkspaceID string         `json:"workspace_id,omitempty"`
	ProjectID   string         `json:"project_id,omitempty"`
	PkgName     string         `json:"pkg_name,omitempty"`
	Meta        map[string]any `json:"meta,omitempty"`
	Confidence  float64        `json:"confidence"`
}

// EffectiveWorkspace 返回契约匹配使用的 workspace 边界。
func (c Contract) EffectiveWorkspace() string {
	if c.WorkspaceID != "" {
		return c.WorkspaceID
	}
	return c.RepoPrefix
}

// EffectiveProject 返回契约匹配使用的 project 边界。
func (c Contract) EffectiveProject() string {
	if c.ProjectID != "" {
		return c.ProjectID
	}
	return c.PkgName
}

// MakeContractID 使用 ToNode 生成规范契约 ID。
func MakeContractID(source ContractType, name, method, typeName, pkg string) string {
	return basetypes.ToNode{
		NodeKind:   basetypes.KindContract,
		Name:       name,
		QualName:   string(source),
		Method:     method,
		TypeName:   typeName,
		PkgName:    pkg,
		IsResolved: true,
	}.ToNodeID()
}

// MakeHTTPContractID 返回 HTTP 契约 ID、规范路径和路径参数名。
func MakeHTTPContractID(method, rawPath string) (contractID string, canonicalPath string, paramNames []string) {
	canonicalPath, paramNames = basetypes.NormalizeRoutePath(rawPath)
	contractID = basetypes.BuildContractID("http", method, canonicalPath)
	return
}

// Registry 保存 resolver 当前轮次需要的契约集合。
type Registry struct {
	mu   sync.RWMutex
	byID map[string][]Contract
}

// NewRegistry 创建空契约注册表。
func NewRegistry() *Registry {
	return &Registry{byID: make(map[string][]Contract)}
}

// Add 添加单个契约。
func (r *Registry) Add(c Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[c.ID] = append(r.byID[c.ID], c)
}

// All 返回全部契约副本。
func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []Contract
	for _, list := range r.byID {
		out = append(out, list...)
	}
	return cloneContracts(out)
}

// ByFile 返回指定文件的契约列表。
func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []Contract
	for _, list := range r.byID {
		for _, c := range list {
			if c.FilePath == filePath {
				out = append(out, c)
			}
		}
	}
	return out
}

// ReplaceByID 替换指定规范 ID 下的契约列表。
func (r *Registry) ReplaceByID(id string, list []Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]Contract, 0, len(list))
	for _, c := range list {
		c.ID = id
		out = append(out, c)
	}
	r.byID[id] = out
}

func cloneContracts(src []Contract) []Contract {
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}
