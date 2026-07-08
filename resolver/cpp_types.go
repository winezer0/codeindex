package resolver

import "strings"

// NormalizeCppType 标准化 C++ 类型字符串，生成统一比对键
// 该函数同时供代码提取器（参数类型标记）、重载解析器（调用处实参类型适配）使用，
// 保证两端类型比对规则完全一致。
// 处理规则：移除模板参数、const/volatile 常量限定符、引用/指针符号、命名空间前缀；
// 对部分标准库别名做统一归一化；
// 保留整型、浮点型的原生区分（如 int / long 区分），确保不同重载函数可正常区分、排序
func NormalizeCppType(raw string) string {
	s := stripCppTemplateArgs(raw)
	s = strings.ReplaceAll(s, "&&", " ")
	s = strings.ReplaceAll(s, "&", " ")
	s = strings.ReplaceAll(s, "*", " ")
	fields := strings.Fields(s)
	kept := fields[:0]
	for _, f := range fields {
		if f == "const" || f == "volatile" {
			continue
		}
		kept = append(kept, f)
	}
	s = strings.Join(kept, " ")
	if i := strings.LastIndex(s, "::"); i >= 0 {
		s = s[i+2:]
	}
	s = strings.TrimSpace(s)
	switch s {
	case "string", "basic_string", "string_view":
		return "string"
	case "unsigned", "unsigned int", "uint", "size_t", "uint32_t", "uint64_t":
		return "unsigned"
	}
	return s
}

// stripCppTemplateArgs 剔除 C++ 类型中的模板尖括号及内部参数
// 基于括号深度遍历，支持嵌套模板，只保留模板外的基础类型部分
func stripCppTemplateArgs(s string) string {
	depth := 0
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}
