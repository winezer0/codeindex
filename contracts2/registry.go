// Package contracts2 提供契约注册表功能。
package contracts2

import (
	"sync"
)

// Registry 是契约的内存注册表。
type Registry struct {
	mu    sync.RWMutex
	byID  map[string]Contract
	byKey map[string][]Contract // key = type + workspace + role
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{
		byID:  make(map[string]Contract),
		byKey: make(map[string][]Contract),
	}
}

// Add 注册一个契约。
func (r *Registry) Add(c Contract) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byID[c.ID] = c
	key := bucketKey(c.Type, c.EffectiveWorkspace(), c.Role)
	r.byKey[key] = append(r.byKey[key], c)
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

func bucketKey(cType ContractType, workspace string, role Role) string {
	return string(cType) + "|" + workspace + "|" + string(role)
}
