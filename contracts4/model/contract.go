// Package model defines contract domain objects and registries.
package model

import (
	"sync"

	"github.com/winezer0/parser/basetypes"
)

// ContractType 琛ㄧず濂戠害鍗忚鎴栬祫婧愮被鍨嬨€?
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

// Role 琛ㄧず濂戠害鍦ㄨ皟鐢ㄥ叧绯讳腑鐨勮鑹层€?
type Role string

const (
	RoleProvider Role = "provider"
	RoleConsumer Role = "consumer"
)

// Contract 鎻忚堪涓€涓湰鍦版垨璺ㄦ枃浠剁殑濂戠害浜嬪疄銆?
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

// EffectiveWorkspace 杩斿洖濂戠害鍖归厤浣跨敤鐨?workspace 杈圭晫銆?
func (c Contract) EffectiveWorkspace() string {
	if c.WorkspaceID != "" {
		return c.WorkspaceID
	}
	return c.RepoPrefix
}

// EffectiveProject 杩斿洖濂戠害鍖归厤浣跨敤鐨?project 杈圭晫銆?
func (c Contract) EffectiveProject() string {
	if c.ProjectID != "" {
		return c.ProjectID
	}
	return c.PkgName
}

// MakeContractID 浣跨敤 ToNode 鐢熸垚瑙勮寖濂戠害 ID銆?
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

// MakeHTTPContractID 杩斿洖 HTTP 濂戠害 ID銆佽鑼冭矾寰勫拰璺緞鍙傛暟鍚嶃€?
func MakeHTTPContractID(method, rawPath string) (contractID string, canonicalPath string, paramNames []string) {
	canonicalPath, paramNames = basetypes.NormalizeRoutePath(rawPath)
	contractID = basetypes.BuildContractID("http", method, canonicalPath)
	return
}

// Registry 鎸?ID銆佽鑹层€佹枃浠跺拰浣滅敤鍩熺储寮曞绾︺€?
type Registry struct {
	mu          sync.RWMutex
	byID        map[string][]Contract
	byKey       map[string][]Contract
	byRepo      map[string][]Contract
	bySymbol    map[string][]Contract
	byFilePath  map[string][]Contract
	byWorkspace map[string][]Contract
}

// NewRegistry 鍒涘缓绌哄绾︽敞鍐岃〃銆?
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

// Add 娣诲姞鍗曚釜濂戠害銆?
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

// All 杩斿洖鎵€鏈夊绾﹀壇鏈€?
func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var out []Contract
	for _, list := range r.byID {
		out = append(out, list...)
	}
	return out
}

// ByID 杩斿洖鎸囧畾 ID 鐨勯涓绾︺€?
func (r *Registry) ByID(id string) (Contract, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.byID[id]
	if len(list) == 0 {
		return Contract{}, false
	}
	return list[0], true
}

// ByFile 杩斿洖鎸囧畾鏂囦欢鐨勫绾﹀垪琛ㄣ€?
func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byFilePath[filePath])
}

// ByTypeAndRole 杩斿洖鎸囧畾绫诲瀷銆佽鑹插拰 workspace 鐨勫绾﹀垪琛ㄣ€?
func (r *Registry) ByTypeAndRole(cType ContractType, role Role, workspace string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byKey[bucketKey(cType, workspace, role)])
}

// Count 杩斿洖娉ㄥ唽琛ㄤ腑鐨勫敮涓€濂戠害 ID 鏁伴噺銆?
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.byID)
}

// ByRepo 杩斿洖鎸囧畾浠撳簱鍓嶇紑涓嬬殑濂戠害鍒楄〃銆?
func (r *Registry) ByRepo(repoPrefix string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byRepo[repoPrefix])
}

// BySymbol 杩斿洖鎸囧畾绗﹀彿鍏宠仈鐨勫绾﹀垪琛ㄣ€?
func (r *Registry) BySymbol(symbolID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.bySymbol[symbolID])
}

// ByWorkspace 杩斿洖鎸囧畾 workspace 涓嬬殑濂戠害鍒楄〃銆?
func (r *Registry) ByWorkspace(workspaceID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneContracts(r.byWorkspace[workspaceID])
}

// AllWorkspaces 杩斿洖娉ㄥ唽琛ㄤ腑鐨?workspace 鍒楄〃銆?
func (r *Registry) AllWorkspaces() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byWorkspace))
	for ws := range r.byWorkspace {
		out = append(out, ws)
	}
	return out
}

// AllIDs 杩斿洖娉ㄥ唽琛ㄤ腑鐨勫绾?ID 鍒楄〃銆?
func (r *Registry) AllIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byID))
	for id := range r.byID {
		out = append(out, id)
	}
	return out
}

// Clear 娓呯┖娉ㄥ唽琛ㄣ€?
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

// EvictRepo 鍒犻櫎鎸囧畾浠撳簱鍓嶇紑涓嬬殑濂戠害骞惰繑鍥炲垹闄ゆ暟閲忋€?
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

// AddAll 涓轰竴缁勫绾﹁缃粨搴撳墠缂€骞跺姞鍏ユ敞鍐岃〃銆?
func (r *Registry) AddAll(contracts []Contract, repoPrefix string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		r.addLocked(contracts[i])
	}
}

// AddAllScoped 涓轰竴缁勫绾﹁缃粨搴撳拰 workspace 浣滅敤鍩熷苟鍔犲叆娉ㄥ唽琛ㄣ€?
func (r *Registry) AddAllScoped(contracts []Contract, repoPrefix, workspaceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		contracts[i].WorkspaceID = workspaceID
		r.addLocked(contracts[i])
	}
}

// ReplaceByID 鏇挎崲鎸囧畾 ID 鐨勫绾﹀垪琛ㄣ€?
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
