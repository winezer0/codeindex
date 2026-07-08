package resolver

import (
	"github.com/winezer0/codeindex/semantic/semtypes"
)

// SetLSPHelper 安装一个解析期 LSP helper。传入 nil 即卸载。
// 必须在 ResolveAll / ResolveFile 之前调用——resolver 不在趟之间缓存任何 LSP 状态，
// 因此在趟之间更换 helper 是安全的，但在趟进行中安装会与并行的 resolveEdge worker
// 产生竞态，不予支持。
func (r *Resolver) SetLSPHelper(h semtypes.LSPHelper) {
	r.lspHelper = h
}

// LSPHelper 返回当前已安装的 helper，未安装时返回 nil。
func (r *Resolver) LSPHelper() semtypes.LSPHelper {
	return r.lspHelper
}
