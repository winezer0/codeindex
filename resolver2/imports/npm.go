package imports

import "strings"

// NpmAliasResolver 重写通过 npm 别名解析的 JS/TS 导入说明符。
// npm 允许类似 `"shared": "npm:@acme/shared-lib@1.4.0"` 的 package.json 依赖声明；
// 此时 `import x from 'shared'` 实际指向 `@acme/shared-lib` 包。
// 不重写的话，解析器会将裸说明符视为外部依赖，指向本地 vendored `@acme/shared-lib` 的跨包边将丢失。
//
// 给定导入文件的仓库前缀图路径和原始导入说明符，
// 实现查找最近的祖先 package.json，检查 dependencies / devDependencies 是否包含
// 由说明符的包部分键控的 npm 别名条目，
// 并返回将该部分替换为别名真实包名的说明符（如 `shared/util` 的子路径保留 `/util` 尾部）。
// 当说明符不是 npm 别名时返回 "" —— 调用方随后使用原始说明符解析。
type NpmAliasResolver func(callerFile, specifier string) string

// RewriteNpmAliasImport 将已安装的 NpmAliasResolver 应用于导入说明符。
// 返回（可能已重写的）说明符以及是否发生了重写。
// 当未安装解析器或说明符不是 npm 别名时，说明符原样返回且 rewritten=false。
// 由 Resolver.resolveImport 和 CrossRepoResolver.resolveImport 共享，
// 以便两个解析 pass 对 npm 别名导入的处理一致。
func RewriteNpmAliasImport(fn NpmAliasResolver, callerFile, importPath string) (string, bool) {
	if fn == nil || callerFile == "" || importPath == "" {
		return importPath, false
	}
	if real := fn(callerFile, importPath); real != "" && real != importPath {
		return real, true
	}
	return importPath, false
}

// NpmPackagePrefix 返回 npm 导入说明符的包部分 —— 寻址包本身的部分，
// 丢弃包内子路径。作用域包保留其 `@scope/name`。
// 当说明符没有子路径时返回 ""（整个说明符已经是包名），以便调用方跳过冗余查找：
//
//	"@acme/shared-lib/util" → "@acme/shared-lib"
//	"lodash/get"            → "lodash"
//	"@acme/shared-lib"      → ""   (无子路径)
//	"lodash"                → ""   (无子路径)
func NpmPackagePrefix(specifier string) string {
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
