// Package contracts3 提供 API 契约引擎。
//
// 三层架构：
//
//	codescan/   — Layer 1: 源码 regex 检测（输入=src bytes → Contract）
//	cfgscan/    — Layer 1: 配置/IDL 检测（输入=文件内容 → Contract）
//	synthesis/  — Layer 2: parser 事件合成（graph Event → Contract）
//	matching/   — Layer 3: 跨文件匹配（graph Contract → CrossLink + 后处理）
package contracts3

import (
	"sync"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// ── 核心类型 ──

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

type Role string

const (
	RoleProvider Role = "provider"
	RoleConsumer Role = "consumer"
)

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

func (c Contract) EffectiveWorkspace() string {
	if c.WorkspaceID != "" {
		return c.WorkspaceID
	}
	return c.RepoPrefix
}

func (c Contract) EffectiveProject() string {
	if c.ProjectID != "" {
		return c.ProjectID
	}
	return c.PkgName
}

// ── Contract ID 构建 ──

func MakeContractID(source ContractType, name, method, typeName, pkg string) string {
	return basetypes.ToNode{
		NodeKind: basetypes.KindContract, Name: name, Method: method,
		TypeName: typeName, PkgName: pkg, Source: string(source), IsResolved: true,
	}.ToNodeID()
}

func MakeHTTPContractID(method, rawPath string) (contractID string, canonicalPath string, paramNames []string) {
	canonicalPath, paramNames = basetypes.NormalizeRoutePath(rawPath)
	contractID = basetypes.BuildContractID("http", method, canonicalPath)
	return
}

// ── Registry ──

type Registry struct {
	mu          sync.RWMutex
	byID        map[string][]Contract
	byKey       map[string][]Contract // key = type + workspace + role
	byRepo      map[string][]Contract
	bySymbol    map[string][]Contract
	byFilePath  map[string][]Contract
	byWorkspace map[string][]Contract
}

func NewRegistry() *Registry {
	return &Registry{
		byID: make(map[string][]Contract), byKey: make(map[string][]Contract),
		byRepo: make(map[string][]Contract), bySymbol: make(map[string][]Contract),
		byFilePath: make(map[string][]Contract), byWorkspace: make(map[string][]Contract),
	}
}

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

func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Contract
	for _, list := range r.byID {
		out = append(out, list...)
	}
	return out
}

func (r *Registry) ByID(id string) (Contract, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.byID[id]
	if len(list) == 0 {
		return Contract{}, false
	}
	return list[0], true
}

func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byFilePath[filePath]
}

func (r *Registry) ByTypeAndRole(cType ContractType, role Role, workspace string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byKey[bucketKey(cType, workspace, role)]
}

func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.byID)
}

func (r *Registry) ByRepo(repoPrefix string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byRepo[repoPrefix]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

func (r *Registry) BySymbol(symbolID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.bySymbol[symbolID]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

func (r *Registry) ByWorkspace(workspaceID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byWorkspace[workspaceID]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

func (r *Registry) AllWorkspaces() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	seen := make(map[string]bool, len(r.byWorkspace))
	for ws := range r.byWorkspace {
		seen[ws] = true
	}
	out := make([]string, 0, len(seen))
	for ws := range seen {
		out = append(out, ws)
	}
	return out
}

func (r *Registry) AllIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byID))
	for id := range r.byID {
		out = append(out, id)
	}
	return out
}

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

func (r *Registry) AddAll(contracts []Contract, repoPrefix string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		r.addLocked(contracts[i])
	}
}

func (r *Registry) AddAllScoped(contracts []Contract, repoPrefix, workspaceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		contracts[i].WorkspaceID = workspaceID
		r.addLocked(contracts[i])
	}
}

// ReplaceByID swaps the contract list for a given ID.
func (r *Registry) ReplaceByID(id string, list []Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[id] = nil
	for _, c := range list {
		c.ID = id
		r.byID[id] = append(r.byID[id], c)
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
}

// bucketKey generates type+workspace+role composite key.
func bucketKey(cType ContractType, workspace string, role Role) string {
	return string(cType) + "|" + workspace + "|" + string(role)
}

func removeFromSliceIndexesLocked(r *Registry, c Contract) {
	key := bucketKey(c.Type, c.EffectiveWorkspace(), c.Role)
	r.byKey[key] = removeContractByIDC(r.byKey[key], c.ID)
	if c.RepoPrefix != "" {
		r.byRepo[c.RepoPrefix] = removeContractByIDC(r.byRepo[c.RepoPrefix], c.ID)
	}
	if c.SymbolID != "" {
		r.bySymbol[c.SymbolID] = removeContractByIDC(r.bySymbol[c.SymbolID], c.ID)
	}
	if c.FilePath != "" {
		r.byFilePath[c.FilePath] = removeContractByIDC(r.byFilePath[c.FilePath], c.ID)
	}
	if ws := c.EffectiveWorkspace(); ws != "" {
		r.byWorkspace[ws] = removeContractByIDC(r.byWorkspace[ws], c.ID)
	}
}

func removeContractByIDC(slice []Contract, id string) []Contract {
	for i, c := range slice {
		if c.ID == id {
			return append(slice[:i], slice[i+1:]...)
		}
	}
	return slice
}

// ── Extractor interface ──

type Extractor interface {
	Extract(filePath string, src []byte, store memstore.Store) []Contract
	SupportedLanguages() []string
}

var globalExtractors []Extractor

func RegisterExtractor(e Extractor) {
	if e != nil {
		globalExtractors = append(globalExtractors, e)
	}
}

func ExtractAll(filePath string, src []byte, store memstore.Store) []Contract {
	var all []Contract
	for _, e := range globalExtractors {
		all = append(all, e.Extract(filePath, src, store)...)
	}
	return all
}
