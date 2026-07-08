package resolver

import "strings"

// NpmAliasResolver 在 JS/TS import specifier 通过 npm 别名解析时重写它。npm 允许
// package.json 的依赖声明为 `"shared": "npm:@acme/shared-lib@1.4.0"`；此时
// `import x from 'shared'` 实际指向包 `@acme/shared-lib`。若不重写，resolver 会
// 把裸 specifier 当作外部依赖，导致指向本地 vendored `@acme/shared-lib` 的
// 跨包边丢失。
//
// 给定导入文件的仓库前缀图路径与逐字 import specifier，实现会查找最近的祖先
// package.json，检查其 dependencies / devDependencies 中是否存在以 specifier 的
// 包部分为键的 npm-alias 条目，并返回将该部分替换为别名真实包名后的 specifier
// （形如 `shared/util` 的子路径保留其 `/util` 尾部）。当 specifier 不是 npm 别名
// 时返回 ""——调用方随后按原 specifier 解析。
//
// 该类型定义在 resolver 包内，使 resolver 对索引器或文件系统没有编译期依赖——
// 索引器构造一个具体实现（从磁盘读取 package.json）并通过 SetNpmAliasResolver 注入。
type NpmAliasResolver func(callerFile, specifier string) string

// SetNpmAliasResolver 安装一个 npm-alias import 重写器。传入 nil 即卸载。
// 必须在 ResolveAll / ResolveFile 之前调用——resolver 不在趟之间缓存任何别名
// 状态，因此趟进行中替换会与并行的 resolveEdge worker 产生竞态，不予支持。
func (r *Resolver) SetNpmAliasResolver(fn NpmAliasResolver) {
	r.npmAlias = fn
}

// SetNpmAliasResolver 在跨仓库 resolver 上安装 npm-alias import 重写器。
// 契约与 Resolver 的同名方法一致。
func (cr *CrossRepoResolver) SetNpmAliasResolver(fn NpmAliasResolver) {
	cr.npmAlias = fn
}

// rewriteNpmAliasImport applies the installed NpmAliasResolver to an
// import specifier. It returns the (possibly rewritten) specifier and
// whether a rewrite happened. When no resolver is installed or the
// specifier is not an npm alias the specifier is returned unchanged
// with rewritten=false. Shared by Resolver.resolveImport and
// CrossRepoResolver.resolveImport so both resolution passes treat
// npm-aliased imports identically.
func rewriteNpmAliasImport(fn NpmAliasResolver, callerFile, importPath string) (string, bool) {
	if fn == nil || callerFile == "" || importPath == "" {
		return importPath, false
	}
	if real := fn(callerFile, importPath); real != "" && real != importPath {
		return real, true
	}
	return importPath, false
}

// npmPackagePrefix returns the package portion of an npm import
// specifier — the part addressing the package itself, with any
// in-package sub-path dropped. A scoped package keeps its
// `@scope/name`. Returns "" when the specifier carries no sub-path
// (the whole specifier is already the package) so callers can skip a
// redundant lookup:
//
//	"@acme/shared-lib/util" → "@acme/shared-lib"
//	"lodash/get"            → "lodash"
//	"@acme/shared-lib"      → ""   (no sub-path)
//	"lodash"                → ""   (no sub-path)
func npmPackagePrefix(specifier string) string {
	if strings.HasPrefix(specifier, "@") {
		// Scoped: package portion is the first two segments.
		first := strings.IndexByte(specifier, '/')
		if first < 0 {
			return ""
		}
		second := strings.IndexByte(specifier[first+1:], '/')
		if second < 0 {
			return "" // exactly `@scope/name`, no sub-path
		}
		return specifier[:first+1+second]
	}
	if i := strings.IndexByte(specifier, '/'); i >= 0 {
		return specifier[:i]
	}
	return ""
}
