// Package language maps indexed language names to tree-sitter grammars。
package language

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

// Resolver maps an indexed language name to its tree-sitter grammar.
// Resolver resolves a language name to a tree-sitter grammar。
type Resolver func(name string) *sitter.Language

// DefaultResolver resolves the languages bundled with astquery。
func DefaultResolver(name string) *sitter.Language {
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

// DefaultLanguageResolver is kept as a descriptive alias for callers migrating from astquery.
// DefaultLanguageResolver is the compatibility name for DefaultResolver。
var DefaultLanguageResolver Resolver = DefaultResolver
