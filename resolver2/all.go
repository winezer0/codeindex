package resolver2

import (
	"github.com/winezer0/codeindex/resolver2/core"
)

// ResolveAll 按注册顺序运行所有已注册的解析组件。
//
// 注意：本函数在运行期间不持有互斥锁。各组件内部自行管理并发安全。
// 这与旧 resolver 的设计一致：ResolveAll 仅在构建临时索引时加锁，
// 核心 worker pool 运行期间释放锁以避免死锁（组件内部可能也需要同一锁）。
func (r *Resolver) ResolveAll() *core.ResolveStats {
	stats := &core.ResolveStats{}
	for _, res := range r.resolvers {
		n := res.Run(r.graph)
		_ = n
	}
	return stats
}

// ResolverCount 返回已注册解析组件的数量（用于测试和调试）。
func (r *Resolver) ResolverCount() int {
	return len(r.resolvers)
}
