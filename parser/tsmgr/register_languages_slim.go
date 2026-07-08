//go:build slim

package tsmgr

import (
	lng "github.com/winezer0/codeindex/parser/languages"
)

// RegisterLanguages is the default entry point when no build tag is specified.
// It delegates to slim mode for backwards compatibility.
func registerLanguages(reg *Registry) {
	// When no tag is specified, use slim mode as default
	// This requires the slim build to be available
	registerSlimLanguages(reg)
}

// registerSlimLanguages 是一个辅助函数，用于包含精简语言的注册逻辑
// 该函数由默认入口点调用
func registerSlimLanguages(reg *Registry) {
	// Main programming languages - 9
	reg.Register(lng.NewGoExtractor())         // gopls
	reg.Register(lng.NewPythonExtractor())     // pyright
	reg.Register(lng.NewJavaScriptExtractor()) // tsserver
	reg.Register(lng.NewTypeScriptExtractor()) // tsserver
	reg.Register(lng.NewRustExtractor())       // rust-analyzer
	reg.Register(lng.NewJavaExtractor())       // jdtls
	reg.Register(lng.NewCExtractor())          // clangd
	reg.Register(lng.NewCppExtractor())        // clangd
	reg.Register(lng.NewCSharpExtractor())     // omnisharp

	// Script languages - 4
	reg.Register(lng.NewPHPExtractor())  // phpactor
	reg.Register(lng.NewRubyExtractor()) // ruby-lsp
	reg.Register(lng.NewBashExtractor()) // bash-language-server
	reg.Register(lng.NewLuaExtractor())  // lua-language-server

	// System/Mobile - 3
	reg.Register(lng.NewSwiftExtractor())  // sourcekit-lsp
	reg.Register(lng.NewKotlinExtractor()) // kotlin-language-server
	reg.Register(lng.NewDartExtractor())   // Flutter (no LSP)

	// Functional languages - 4
	reg.Register(lng.NewHaskellExtractor()) // haskell-language-server
	reg.Register(lng.NewElixirExtractor())  // elixir-ls
	reg.Register(lng.NewOCamlExtractor())   // ocamllsp
	reg.Register(lng.NewZigExtractor())     // zls

	// Data/Config formats - 6
	reg.Register(lng.NewJSONExtractor())     // json-language-server
	reg.Register(lng.NewYAMLExtractor())     // yaml-language-server
	reg.Register(lng.NewTOMLExtractor())     // no LSP
	reg.Register(lng.NewSQLExtractor())      // no LSP
	reg.Register(lng.NewHCLExtractor())      // terraform-ls
	reg.Register(lng.NewMarkdownExtractor()) // no LSP

	// Infrastructure - 2
	reg.Register(lng.NewDockerfileExtractor()) // no LSP
	reg.Register(lng.NewProtobufExtractor())   // no LSP

	// Web/UI - 2
	reg.Register(lng.NewHTMLExtractor()) // no LSP
	reg.Register(lng.NewCSSExtractor())  // no LSP

	// Other common - 2
	reg.Register(lng.NewScalaExtractor()) // no LSP (JVM)

	// Template Engines (8)
	reg.Register(lng.NewJinjaExtractor())      // Jinja2 (Flask, Django, Ansible)
	reg.Register(lng.NewERBExtractor())        // ERB (Rails)
	reg.Register(lng.NewLiquidExtractor())     // Liquid (Jekyll, Shopify)
	reg.Register(lng.NewBladeExtractor())      // Blade (Laravel)
	reg.Register(lng.NewTwigExtractor())       // Twig (Symfony)
	reg.Register(lng.NewEJSExtractor())        // EJS (Express)
	reg.Register(lng.NewHandlebarsExtractor()) // Handlebars/Mustache
	reg.Register(lng.NewPugExtractor())        // Pug/Jade

	// Slim Forest Languages
	registerSlimForestLanguages(reg)

	// ObjC registered last so it wins the `.m` extension
	reg.Register(lng.NewObjCExtractor()) // clangd (ObjC support)
}
