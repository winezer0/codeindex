package contracts

import (
	"strings"
	"sync"
)

// Registry 全局契约注册表，收集所有仓库识别出的契约，提供多维度索引快速查询
type Registry struct {
	mu          sync.RWMutex          // 读写互斥锁，并发读写安全
	byID        map[string][]Contract // 契约ID -> 对应全部契约列表
	byRepo      map[string][]Contract // 仓库前缀 -> 该仓库所有契约
	bySymbol    map[string][]Contract // 符号ID -> 挂载在该符号上的契约
	byFilePath  map[string][]Contract // 文件路径 -> 该文件内定义的所有契约
	byWorkspace map[string][]Contract // 工作空间ID -> 该工作空间全部契约
}

// NewRegistry 创建空的契约注册表实例并初始化所有索引map
func NewRegistry() *Registry {
	return &Registry{
		byID:        make(map[string][]Contract),
		byRepo:      make(map[string][]Contract),
		bySymbol:    make(map[string][]Contract),
		byFilePath:  make(map[string][]Contract),
		byWorkspace: make(map[string][]Contract),
	}
}

// Add 单条契约写入注册表，同步更新全部维度索引
func (r *Registry) Add(c Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[c.ID] = append(r.byID[c.ID], c)
	r.byRepo[c.RepoPrefix] = append(r.byRepo[c.RepoPrefix], c)
	if c.SymbolID != "" {
		r.bySymbol[c.SymbolID] = append(r.bySymbol[c.SymbolID], c)
	}
	r.byFilePath[c.FilePath] = append(r.byFilePath[c.FilePath], c)
	r.byWorkspace[c.EffectiveWorkspace()] = append(r.byWorkspace[c.EffectiveWorkspace()], c)
}

// AddAll 批量新增一批契约，统一设置这批契约的仓库前缀；
// 契约自身已有的 WorkspaceID / ProjectID 会保留不覆盖，如需批量填充空间标识使用 AddAllScoped
func (r *Registry) AddAll(contracts []Contract, repoPrefix string) {
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		r.Add(contracts[i])
	}
}

// AddAllScoped 批量插入多条契约，赋值仓库前缀；传入非空值时，同步赋值 WorkspaceID / ProjectID 标识。
// 逻辑与索引器通过 Indexer.applyRepoPrefix 给图节点赋值的逻辑保持一致。
// 若传入空的 workspaceID / projectID 参数，不会修改契约已有的对应值
// （单文件解析器可预先为多仓库路径匹配赋值更精细的 projectID，本方法不会将其覆盖回仓库默认值）。
func (r *Registry) AddAllScoped(contracts []Contract, repoPrefix, workspaceID, projectID string) {
	for i := range contracts {
		contracts[i].RepoPrefix = repoPrefix
		if workspaceID != "" && contracts[i].WorkspaceID == "" {
			contracts[i].WorkspaceID = workspaceID
		}
		if projectID != "" && contracts[i].ProjectID == "" {
			contracts[i].ProjectID = projectID
		}
		r.Add(contracts[i])
	}
}

// ReplaceByID 替换某个契约ID对应的全部契约列表。
// 用于后置处理流程原地修改契约元数据（例如跨文件处理器解析、重新执行Schema增强）。
// 会重建受影响条目对应的仓库/符号/文件维度索引，保证后续查询数据一致。
func (r *Registry) ReplaceByID(id string, list []Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// 从所有辅助索引中移除该ID对应的全部旧条目
	for _, old := range r.byID[id] {
		r.byRepo[old.RepoPrefix] = removeContract(r.byRepo[old.RepoPrefix], old)
		if old.SymbolID != "" {
			r.bySymbol[old.SymbolID] = removeContract(r.bySymbol[old.SymbolID], old)
		}
		r.byFilePath[old.FilePath] = removeContract(r.byFilePath[old.FilePath], old)
		r.byWorkspace[old.EffectiveWorkspace()] = removeContract(r.byWorkspace[old.EffectiveWorkspace()], old)
	}
	r.byID[id] = nil

	// Re-insert.
	for _, c := range list {
		r.byID[id] = append(r.byID[id], c)
		r.byRepo[c.RepoPrefix] = append(r.byRepo[c.RepoPrefix], c)
		if c.SymbolID != "" {
			r.bySymbol[c.SymbolID] = append(r.bySymbol[c.SymbolID], c)
		}
		r.byFilePath[c.FilePath] = append(r.byFilePath[c.FilePath], c)
		r.byWorkspace[c.EffectiveWorkspace()] = append(r.byWorkspace[c.EffectiveWorkspace()], c)
	}
}

// TypeLookup 根据裸类型名解析出该类型定义对应的符号ID。
// 可选参数 repoHint 用于在多仓库存在同名类型时，优先匹配与当前契约同仓库的定义。
// 返回空切片代表无匹配；单条结果代表唯一确定可替换；多条结果代表存在歧义，升级流程会保留原始裸类型名不做替换。
type TypeLookup func(name, repoHint string) []string

// UpgradeBareTypeRefs 遍历注册表内所有契约，
// 当类型查询返回唯一匹配时，将 Meta["request_type"] / Meta["response_type"] 内的裸类型名重写为符号ID。
// 元数据值如果已经是标准符号ID格式（包含"::"）则跳过处理。
// 该后置流程与提取阶段的单文件类型解析互补，专门处理类型定义在其他文件、无法在单文件解析阶段完成解析的场景。
func (r *Registry) UpgradeBareTypeRefs(lookup TypeLookup) {
	r.mu.Lock()
	defer r.mu.Unlock()
	upgrade := func(meta map[string]any, key, repoHint string) {
		v, ok := meta[key].(string)
		if !ok || v == "" || strings.Contains(v, "::") {
			return
		}
		candidates := lookup(v, repoHint)
		if len(candidates) == 1 {
			meta[key] = candidates[0]
		}
	}
	for id, list := range r.byID {
		for i := range list {
			if list[i].Meta == nil {
				continue
			}
			upgrade(list[i].Meta, "request_type", list[i].RepoPrefix)
			upgrade(list[i].Meta, "response_type", list[i].RepoPrefix)
		}
		r.byID[id] = list
	}
	// 将元数据变更同步至其他索引保证查询一致性；
	// 仓库/符号/文件索引存储的是契约值副本，因此需要重新遍历同步修改
	syncMeta := func(m map[string][]Contract) {
		for k, list := range m {
			for i := range list {
				if list[i].Meta == nil {
					continue
				}
				upgrade(list[i].Meta, "request_type", list[i].RepoPrefix)
				upgrade(list[i].Meta, "response_type", list[i].RepoPrefix)
			}
			m[k] = list
		}
	}
	syncMeta(r.byRepo)
	syncMeta(r.bySymbol)
	syncMeta(r.byFilePath)
}

// ByID 返回匹配指定契约ID的全部契约
func (r *Registry) ByID(id string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byID[id]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// ByRepo 返回归属指定仓库前缀的全部契约
func (r *Registry) ByRepo(repoPrefix string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byRepo[repoPrefix]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// BySymbol 返回挂载在指定符号上的全部契约
func (r *Registry) BySymbol(symbolID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.bySymbol[symbolID]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// ByFile 返回指定文件内识别出的全部契约
func (r *Registry) ByFile(filePath string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byFilePath[filePath]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// ByWorkspace 返回实际工作空间（优先WorkspaceID，无则使用仓库前缀）匹配指定workspaceID的所有契约。
// 用于分工作空间执行 contracts check 校验，各工作空间的匹配流程仅读取自身所属契约。
func (r *Registry) ByWorkspace(workspaceID string) []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byWorkspace[workspaceID]
	out := make([]Contract, len(src))
	copy(out, src)
	return out
}

// AllWorkspaces 返回注册表中已存在、去重后的全部实际工作空间标识列表。
// 匹配器依靠该列表驱动分工作空间的契约配对流程。
func (r *Registry) AllWorkspaces() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.byWorkspace))
	for ws := range r.byWorkspace {
		out = append(out, ws)
	}
	return out
}

// AllIDs 返回注册表中去重后的全部契约ID列表
func (r *Registry) AllIDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.byID))
	for id := range r.byID {
		ids = append(ids, id)
	}
	return ids
}

// All 返回注册表内所有契约，自动去重避免多索引重复返回同一条契约
func (r *Registry) All() []Contract {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []Contract
	seen := make(map[string]bool)
	for _, contracts := range r.byID {
		for _, c := range contracts {
			key := c.ID + "|" + c.FilePath + "|" + c.SymbolID + "|" + string(c.Role)
			if !seen[key] {
				seen[key] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// Clear 清空注册表内所有契约，重置全部索引
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID = make(map[string][]Contract)
	r.byRepo = make(map[string][]Contract)
	r.bySymbol = make(map[string][]Contract)
	r.byFilePath = make(map[string][]Contract)
	r.byWorkspace = make(map[string][]Contract)
}

// EvictRepo 驱逐归属指定仓库前缀的全部契约，返回删除契约总条数
func (r *Registry) EvictRepo(repoPrefix string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	contracts := r.byRepo[repoPrefix]
	if len(contracts) == 0 {
		return 0
	}

	// Remove from byID index.
	for _, c := range contracts {
		r.byID[c.ID] = removeContract(r.byID[c.ID], c)
		if len(r.byID[c.ID]) == 0 {
			delete(r.byID, c.ID)
		}
	}

	// Remove from bySymbol index.
	for _, c := range contracts {
		if c.SymbolID != "" {
			r.bySymbol[c.SymbolID] = removeContract(r.bySymbol[c.SymbolID], c)
			if len(r.bySymbol[c.SymbolID]) == 0 {
				delete(r.bySymbol, c.SymbolID)
			}
		}
	}

	// Remove from byFilePath index.
	for _, c := range contracts {
		r.byFilePath[c.FilePath] = removeContract(r.byFilePath[c.FilePath], c)
		if len(r.byFilePath[c.FilePath]) == 0 {
			delete(r.byFilePath, c.FilePath)
		}
	}

	// Remove from byWorkspace index. A workspace can span multiple
	// repos by design, so a workspace bucket may still have entries
	// from sibling repos after this evict — we only delete the bucket
	// when it goes empty.
	for _, c := range contracts {
		ws := c.EffectiveWorkspace()
		r.byWorkspace[ws] = removeContract(r.byWorkspace[ws], c)
		if len(r.byWorkspace[ws]) == 0 {
			delete(r.byWorkspace, ws)
		}
	}

	removed := len(contracts)
	delete(r.byRepo, repoPrefix)
	return removed
}

// removeContract 过滤契约切片，剔除与target完全匹配的契约，返回过滤后的新切片
// 匹配判定条件：ID、文件路径、符号ID、角色、仓库前缀全部一致
func removeContract(contracts []Contract, target Contract) []Contract {
	out := contracts[:0]
	for _, c := range contracts {
		if c.FilePath == target.FilePath && c.SymbolID == target.SymbolID &&
			c.Role == target.Role && c.ID == target.ID && c.RepoPrefix == target.RepoPrefix {
			continue
		}
		out = append(out, c)
	}
	return out
}
