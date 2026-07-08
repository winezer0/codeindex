// Package stdlib 提供多语言标准库相关的工具函数，
// 包括类型声明判断、函数签名提取、关键字识别等通用能力。
package stdlib

import "strings"

// IsTypeDeclLine 判断一行文本是否为类型/函数声明。
// 支持跨语言前缀匹配，包括 Go、Python、TypeScript、Java、C#、Rust、Swift 等。
func IsTypeDeclLine(line string) bool {
	prefixes := []string{
		"func ", "type ", "var ", "const ",
		"def ", "class ", "async def ",
		"function ", "async function ", "interface ", "enum ",
		"public ", "private ", "protected ", "internal ",
		"fn ", "struct ", "enum ", "trait ", "impl ", "const ",
		"class ", "struct ", "enum ", "protocol ", "extension ",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(line, p) {
			return true
		}
	}
	if strings.Contains(line, "(") && !strings.Contains(line, "=") && !strings.Contains(line, ";") {
		return true
	}
	return false
}
