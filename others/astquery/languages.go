package astquery

import (
	sitter "github.com/winezer0/parser/tsitter"
	bashlang "github.com/winezer0/parser/tsitter/bash"
	clang "github.com/winezer0/parser/tsitter/c"
	cpplang "github.com/winezer0/parser/tsitter/cpp"
	csharplang "github.com/winezer0/parser/tsitter/csharp"
	elixirlang "github.com/winezer0/parser/tsitter/elixir"
	golang "github.com/winezer0/parser/tsitter/golang"
	javalang "github.com/winezer0/parser/tsitter/java"
	jslang "github.com/winezer0/parser/tsitter/javascript"
	kotlinlang "github.com/winezer0/parser/tsitter/kotlin"
	phplang "github.com/winezer0/parser/tsitter/php"
	pylang "github.com/winezer0/parser/tsitter/python"
	rubylang "github.com/winezer0/parser/tsitter/ruby"
	rustlang "github.com/winezer0/parser/tsitter/rust"
	scalalang "github.com/winezer0/parser/tsitter/scala"
	tsxlang "github.com/winezer0/parser/tsitter/tsx"
	tslang "github.com/winezer0/parser/tsitter/typescript"
)

// DefaultLanguageResolver 将 KindFile 节点上存储的语言字符串映射到
// 其 tree-sitter 绑定。该映射涵盖捆绑探测器引用的每种语言，
// 以及少量用于原始模式查询的额外语言。在此列表之外的语言返回 nil —
// 引擎随后跳过匹配的目标（当语法不可用时 ast-grep 行为相同）。
//
// 扩展：在此处添加导入和条目。探测器定义通过字符串引用语言，
// 而不是通过绑定指针，因此在此处添加语言不需要触碰 detectors.go。
func DefaultLanguageResolver(name string) *sitter.Language {
	switch name {
	case "go":
		return golang.GetLanguage()
	case "python":
		return pylang.GetLanguage()
	case "javascript":
		return jslang.GetLanguage()
	case "typescript":
		// The plain .ts grammar handles JSX-free TypeScript. .tsx
		// targets get retagged as "tsx" upstream so JSX-using
		// detectors compile against the TSX grammar below.
		return tslang.GetLanguage()
	case "tsx":
		// Superset of the TS grammar that exposes JSX nodes
		// (jsx_element, jsx_attribute, …). Picked for .tsx targets
		// so detectors that look for JSX shapes can compile cleanly.
		return tsxlang.GetLanguage()
	case "ruby":
		return rubylang.GetLanguage()
	case "java":
		return javalang.GetLanguage()
	case "kotlin":
		return kotlinlang.GetLanguage()
	case "scala":
		return scalalang.GetLanguage()
	case "rust":
		return rustlang.GetLanguage()
	case "elixir":
		return elixirlang.GetLanguage()
	case "php":
		return phplang.GetLanguage()
	case "c":
		return clang.GetLanguage()
	case "cpp", "c++":
		return cpplang.GetLanguage()
	case "csharp", "c#":
		return csharplang.GetLanguage()
	case "bash", "shell", "sh":
		return bashlang.GetLanguage()
	}
	return nil
}
