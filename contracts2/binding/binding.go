// Package binding 提供契约绑定功能。
package binding

import (
	"github.com/winezer0/codeindex/contracts2"
)

// Resolver 定义契约绑定解析器接口。
type Resolver interface {
	// Resolve 尝试将 unresolved 契约绑定到具体目标。
	Resolve(c contracts2.Contract, candidates []NodeInfo) (resolved string, confidence float64, ok bool)
}

// NodeInfo 描述候选节点。
type NodeInfo struct {
	ID       string
	Name     string
	Kind     string
	FilePath string
	Line     int
	Meta     map[string]any
}

// ResolveContract 使用解析器尝试绑定契约。
func ResolveContract(c contracts2.Contract, candidates []NodeInfo, resolvers []Resolver) (string, float64, bool) {
	for _, r := range resolvers {
		if resolved, conf, ok := r.Resolve(c, candidates); ok && conf > 0.8 {
			return resolved, conf, true
		}
	}
	return "", 0, false
}

// NameBasedResolver 基于名称的简单解析器。
type NameBasedResolver struct{}

func (r NameBasedResolver) Resolve(c contracts2.Contract, candidates []NodeInfo) (string, float64, bool) {
	if c.SymbolID == "" {
		return "", 0, false
	}
	for _, cand := range candidates {
		if cand.Name == c.SymbolID {
			return cand.ID, 0.9, true
		}
	}
	return "", 0, false
}

// Ensure contracts2 is used
var _ = contracts2.Contract{}
