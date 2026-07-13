// Package contracts2 提供契约注册表功能。
package contracts2

import (
	"sync"
)

// Registry 是契约的内存注册表，提供多维索引。
type Registry struct {
	mu          sync.RWMutex
	byID        map[string]Contract
	byKey       map[string][]Contract // key = type + workspace + role
	byRepo      map[string][]Contract // repoPrefix → contracts
	bySymbol    map[string][]Contract // symbolID → contracts
	byFilePath  map[string][]Contract // filePath → contracts
	byWorkspace map[string][]Contract // workspace → contracts
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{
		byID:        make(map[string]Contract),
		byKey:       make(map[string][]Contract),
		byRepo:      make(map[string][]Contract),
		bySymbol:    make(map[string][]Contract),
		byFilePath:  make(map[string][]Contract),
		byWorkspace: make(map[string][]Contract),
	}
}

// Add 注册一个契约，同时更新所有索引。
func (r *Registry) Add(c Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addLocked(c)
}

// addLocked 在持有锁的情况下添加契约到所有索引。
func (r *Registry) addLocked(c Contract) {
	r.byID[c.ID] = c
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
	ws := c.EffectiveWorkspace()
	if ws != "" {
		r.byWorkspace[ws] = append(r.byWorkspace[ws], c)
	}
}

// AddAll 批量插入契约，统一设置 RepoPrefix。
func (r *Registry) AddAll(contracts []Contract, repoPrefix string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range contracts {
		c.RepoPrefix = repoPrefix
		r.addLocked(c)
	}
}

// AddAllScoped 批量插入契约，统一设置 RepoPrefix 与 WorkspaceID。
func (r *Registry) AddAllScoped(contracts []Contract, repoPrefix, workspaceID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range contracts {
		c.RepoPrefix = repoPrefix
		c.WorkspaceID = workspaceID
		r.addLocked(c)
	}
}

// ByID 按 ID 查询契约。
func (r *Registry) ByID(id string) (Contract, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.byID[id]
	return c, ok
}

// All 返回所有契约。
func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Contract, 0, len(r.byID))
	for _, c := range r.byID {
		out = append(out, c)
	}
	return out
}

// ByTypeAndRole 按类型和工作空间查询契约。
func (r *Registry) ByTypeAndRole(cType ContractType, role Role, workspace string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byKey[bucketKey(cType, workspace, role)]
}

// Count 返回注册表中契约总数。
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.byID)
}

// ByRepo 按仓库前缀查询契约列表。
func (r *Registry) ByRepo(repoPrefix string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	// 返回副本避免外部修改
	src := r.byRepo[repoPrefix]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// BySymbol 按符号 ID 查询关联的契约列表。
func (r *Registry) BySymbol(symbolID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.bySymbol[symbolID]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// ByFile 按文件路径查询关联的契约列表。
func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byFilePath[filePath]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// ByWorkspace 按工作空间 ID 查询契约列表。
func (r *Registry) ByWorkspace(workspaceID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byWorkspace[workspaceID]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// AllWorkspaces 返回所有不重复的工作空间 ID 列表。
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

// AllIDs 返回所有不重复的契约 ID 列表。
func (r *Registry) AllIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byID))
	for id := range r.byID {
		out = append(out, id)
	}
	return out
}

// Clear 清空注册表中所有索引。
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID = make(map[string]Contract)
	r.byKey = make(map[string][]Contract)
	r.byRepo = make(map[string][]Contract)
	r.bySymbol = make(map[string][]Contract)
	r.byFilePath = make(map[string][]Contract)
	r.byWorkspace = make(map[string][]Contract)
}

// EvictRepo 删除指定仓库前缀的所有契约，返回被删除的数量。
func (r *Registry) EvictRepo(repoPrefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	contracts := r.byRepo[repoPrefix]
	for _, c := range contracts {
		delete(r.byID, c.ID)
		r.removeFromSliceIndexesLocked(c)
	}
	delete(r.byRepo, repoPrefix)
	return len(contracts)
}

// ReplaceByID 替换指定 ID 对应的全部契约索引条目。
// 先移除旧条目（如存在），再将新列表中的所有契约以该 ID 写入各索引。
func (r *Registry) ReplaceByID(id string, list []Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if old, ok := r.byID[id]; ok {
		r.removeFromSliceIndexesLocked(old)
	}
	delete(r.byID, id)
	for _, c := range list {
		c.ID = id
		r.addLocked(c)
	}
}

// --- 内部辅助函数 ---

// removeFromSliceIndexesLocked 从所有切片索引中移除指定契约（持有锁时调用）。
func (r *Registry) removeFromSliceIndexesLocked(c Contract) {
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
	ws := c.EffectiveWorkspace()
	if ws != "" {
		r.byWorkspace[ws] = removeContractByID(r.byWorkspace[ws], c.ID)
	}
}

// removeContractByID 从切片中移除指定 ID 的契约，返回新切片。
func removeContractByID(slice []Contract, id string) []Contract {
	for i, c := range slice {
		if c.ID == id {
			return append(slice[:i], slice[i+1:]...)
		}
	}
	return slice
}

// bucketKey 生成类型+工作空间+角色的聚合键。
func bucketKey(cType ContractType, workspace string, role Role) string {
	return string(cType) + "|" + workspace + "|" + string(role)
}
