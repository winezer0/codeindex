package stdlib

import "strings"

// IsStdLib 判断指定语言的包路径是否为标准库。
// 整合了 resolver 和 scip 包中的判断逻辑。
func IsStdLib(lang, pkgPath string) bool {
	if pkgPath == "" {
		return false
	}

	// 1. 优先使用每种语言特有的匹配方案表 (针对需要特殊处理的语言)
	switch lang {
	case "go":
		if isGoStdlib(pkgPath) {
			return true
		}
	case "python":
		if isPythonStdlib(pkgPath) {
			return true
		}
	case "javascript", "typescript":
		if isNodeCoreModule(pkgPath) {
			return true
		}
	case "rust":
		if isRustStdlib(pkgPath) {
			return true
		}
	}

	// 2. 兜底使用前缀匹配表 (包含 Java, C#, Rust 等语言的通用前缀匹配)
	return isStdLibByPrefix(lang, pkgPath)
}

// isStdLibByPrefix 使用前缀表判断是否为标准库 (原 scip.isStdLib)
func isStdLibByPrefix(lang, pkgPath string) bool {
	for _, entry := range stdlibTable {
		if entry.Language != lang {
			continue
		}
		for _, prefix := range entry.Prefixes {
			if pkgPath == prefix {
				return true
			}

			if hasSepSuffix(prefix) {
				// 已带分隔符后缀，HasPrefix 即可涵盖精确相等和子路径
				if strings.HasPrefix(pkgPath, prefix) {
					return true
				}
			} else {
				for _, sep := range stdlibSeparators {
					if strings.HasPrefix(pkgPath, prefix+sep) {
						return true
					}
				}
			}
		}
	}
	return false
}

// isInStdlibTable 检查 name 是否精确匹配 stdlibTable 中指定语言的某一项前缀。
// 不做前缀展开，仅做精确相等匹配。
func isInStdlibTable(lang, name string) bool {
	for _, entry := range stdlibTable {
		if entry.Language != lang {
			continue
		}
		for _, prefix := range entry.Prefixes {
			if name == prefix {
				return true
			}
		}
	}
	return false
}

// hasSepSuffix 判断 prefix 是否已以命名空间分隔符结尾。
func hasSepSuffix(s string) bool {
	for _, sep := range stdlibSeparators {
		if strings.HasSuffix(s, sep) {
			return true
		}
	}
	return false
}

// hasDottedPrefix 判断 importPath 是否等于 roots 中的某一个，或者以其作为点号分隔的命名空间前缀。
func hasDottedPrefix(importPath string, roots ...string) bool {
	for _, r := range roots {
		if importPath == r || strings.HasPrefix(importPath, r+".") {
			return true
		}
	}
	return false
}

// pyTopLevelModule 返回 Python 导入路径的第一个点号分隔的组件（顶级模块名）。
func pyTopLevelModule(importPath string) string {
	if i := strings.IndexByte(importPath, '.'); i >= 0 {
		return importPath[:i]
	}
	return importPath
}

// rustRootModule 返回 Rust 路径的第一个命名空间分隔符之前的根模块名。
// 分隔符包括 :: 和 /，例如 "std::collections::HashMap" → "std"，"core/foo" → "core"。
func rustRootModule(path string) string {
	if i := strings.IndexAny(path, ":/"); i >= 0 {
		return path[:i]
	}
	return path
}

// isNodeCoreModule 判断 spec 是否为 Node.js 的内置核心模块。
func isNodeCoreModule(spec string) bool {
	s := strings.TrimPrefix(spec, "node:")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	return isInStdlibTable("javascript", s)
}

// isGoStdlib 判断是否为 Go 标准库。
// Go 标准库的特点是第一段不包含点号（如 fmt, net/http），而第三方库通常包含域名（如 github.com/...）。
func isGoStdlib(path string) bool {
	if path == "" {
		return false
	}
	firstSlash := strings.IndexByte(path, '/')
	var firstSegment string
	if firstSlash < 0 {
		firstSegment = path
	} else {
		firstSegment = path[:firstSlash]
	}
	return strings.IndexByte(firstSegment, '.') < 0
}

// isRustStdlib Rust 的特殊处理：提取根模块名后走前缀匹配兜底
func isRustStdlib(pkgPath string) bool {
	pkgPath = rustRootModule(pkgPath)
	return isInStdlibTable("rust", pkgPath)
}

// isPythonStdlib 判断顶级模块名是否属于 Python 标准库。
func isPythonStdlib(pkgPath string) bool {
	return isInStdlibTable("python", pyTopLevelModule(pkgPath))
}
