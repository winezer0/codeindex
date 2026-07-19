// Package model defines contract domain objects and registries.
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

// Registry 按 ID、角色、文件和作用域索引契约。
type Registry struct {
	mu          sync.RWMutex
	byID        map[string][]Contract
	byKey       map[string][]Contract
	byRepo      map[string][]Contract
	bySymbol    map[string][]Contract
	byFilePath  map[string][]Contract
	byWorkspace map[string][]Contract
}

// NewRegistry 创建空契约注册表。
func NewRegistry() *Registry {
	return &Registry{
		byID:        make(map[string][]Contract),
		byKey:       make(map[string][]Contract),
		byRepo:      make(map[string][]Contract),
		bySymbol:    make(map[string][]Contract),
		byFilePath:  make(map[string][]Contract),
		byWorkspace: make(map[string][]Contract),
	}
}

// Add 添加单个契约。
func (r *Registry) Add(c Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addLocked(c)
}

func (r *Registry) addLocked(c Contract) {
	r.byID[c.ID] = append(r.byID[c.ID], c)
	key := bucketKey(c.Type, c.EffectiveWorkspace(), c.Role)
	r.byKey[key] = append(r.byKey[key], c)
	if c.RepoPrefix != "" {
		r.byRepo[c.RepoPrefix] = append(r.byRepo[c.RepoPrefix], c)
	}
	if c.SymbolID != "" {
		r.bySymbol[c.SymbolID] = append(r.bySymbol[c.SymbolID], c)
	}
	if c.FilePath != "" {
		r.byFilePath[c.FilePath] = append(r.byFilePath[c.FilePath], c)
	}
	if ws := c.EffectiveWorkspace(); ws != "" {
		r.byWorkspace[ws] = append(r.byWorkspace[ws], c)
	}
}

// All 返回所有契约副本。
func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Contract
	for _, list := range r.byID {
		out = append(out, list...)
	}
	return out
}

// ByID 返回指定 ID 的首个契约。
func (r *Registry) ByID(id string) (Contract, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.byID[id]
	if len(list) == 0 {
		return Contract{}, false
	}
	return list[0], true
}

// ByFile 返回指定文件的契约列表。
func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byFilePath[filePath])
}

// ByTypeAndRole 返回指定类型、角色和 workspace 的契约列表。
func (r *Registry) ByTypeAndRole(cType ContractType, role Role, workspace string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byKey[bucketKey(cType, workspace, role)])
}

// Count 返回注册表中的唯一契约 ID 数量。
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.byID)
}

// ByRepo 返回指定仓库前缀下的契约列表。
func (r *Registry) ByRepo(repoPrefix string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byRepo[repoPrefix])
}

// BySymbol 返回指定符号关联的契约列表。
func (r *Registry) BySymbol(symbolID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.bySymbol[symbolID])
}

// ByWorkspace 返回指定 workspace 下的契约列表。
func (r *Registry) ByWorkspace(workspaceID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byWorkspace[workspaceID])
}

// AllWorkspaces 返回注册表中的 workspace 列表。
func (r *Registry) AllWorkspaces() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byWorkspace))
	for ws := range r.byWorkspace {
		out = append(out, ws)
	}
	return out
}

// AllIDs 返回注册表中的契约 ID 列表。
func (r *Registry) AllIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byID))
	for id := range r.byID {
		out = append(out, id)
	}
	return out
}

// Clear 清空注册表。
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID = make(map[string][]Contract)
	r.byKey = make(map[string][]Contract)
	r.byRepo = make(map[string][]Contract)
	r.bySymbol = make(map[string][]Contract)
	r.byFilePath = make(map[string][]Contract)
	r.byWorkspace = make(map[string][]Contract)
}

// EvictRepo 删除指定仓库前缀下的契约并返回删除数量。
func (r *Registry) EvictRepo(repoPrefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	contracts := r.byRepo[repoPrefix]
	for _, c := range contracts {
		delete(r.byID, c.ID)
		removeFromSliceIndexesLocked(r, c)
	}
	delete(r.byRepo, repoPrefix)
	return len(contracts)
}

// AddAll 为一组契约设置仓库前缀并加入注册表。
func (r *Registry) AddAll(contracts []Contract, repoPrefix string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		r.addLocked(contracts[i])
	}
}

// AddAllScoped 为一组契约设置仓库和 workspace 作用域并加入注册表。
func (r *Registry) AddAllScoped(contracts []Contract, repoPrefix, workspaceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		contracts[i].WorkspaceID = workspaceID
		r.addLocked(contracts[i])
	}
}

// ReplaceByID 替换指定 ID 的契约列表。
func (r *Registry) ReplaceByID(id string, list []Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[id] = nil
	for _, c := range list {
		c.ID = id
		r.byID[id] = append(r.byID[id], c)
		r.addIndexesLocked(c)
	}
}

func (r *Registry) addIndexesLocked(c Contract) {
	if c.RepoPrefix != "" {
		r.byRepo[c.RepoPrefix] = append(r.byRepo[c.RepoPrefix], c)
	}
	if c.SymbolID != "" {
		r.bySymbol[c.SymbolID] = append(r.bySymbol[c.SymbolID], c)
	}
	if c.FilePath != "" {
		r.byFilePath[c.FilePath] = append(r.byFilePath[c.FilePath], c)
	}
	if ws := c.EffectiveWorkspace(); ws != "" {
		r.byWorkspace[ws] = append(r.byWorkspace[ws], c)
	}
}

func bucketKey(cType ContractType, workspace string, role Role) string {
	return string(cType) + "|" + workspace + "|" + string(role)
}

func removeFromSliceIndexesLocked(r *Registry, c Contract) {
	key := bucketKey(c.Type, c.EffectiveWorkspace(), c.Role)
	r.byKey[key] = removeContractByID(r.byKey[key], c.ID)
	if c.RepoPrefix != "" {
		r.byRepo[c.RepoPrefix] = removeContractByID(r.byRepo[c.RepoPrefix], c.ID)
	}
	if c.SymbolID != "" {
		r.bySymbol[c.SymbolID] = removeContractByID(r.bySymbol[c.SymbolID], c.ID)
	}
	if c.FilePath != "" {
		r.byFilePath[c.FilePath] = removeContractByID(r.byFilePath[c.FilePath], c.ID)
	}
	if ws := c.EffectiveWorkspace(); ws != "" {
		r.byWorkspace[ws] = removeContractByID(r.byWorkspace[ws], c.ID)
	}
}

func removeContractByID(slice []Contract, id string) []Contract {
	for i, c := range slice {
		if c.ID == id {
			return append(slice[:i], slice[i+1:]...)
		}
	}
	return slice
}

func cloneContracts(src []Contract) []Contract {
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}
