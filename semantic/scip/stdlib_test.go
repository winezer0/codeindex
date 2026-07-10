package scip

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/pkg/stdlib"
	"github.com/winezer0/parser/basetypes"
)

func TestIsStdLib(t *testing.T) {
	tests := []struct {
		name string
		lang string
		pkg  string
		want bool
	}{
		// Go 标准库
		{name: "Go fmt", lang: "go", pkg: "fmt", want: true},
		{name: "Go net/http", lang: "go", pkg: "net/http", want: true},
		{name: "Go encoding/json", lang: "go", pkg: "encoding/json", want: true},
		{name: "Go strings", lang: "go", pkg: "strings", want: true},
		{name: "Go sync", lang: "go", pkg: "sync", want: true},
		{name: "Go io/ioutil", lang: "go", pkg: "io/ioutil", want: true},
		{name: "Go subpackage", lang: "go", pkg: "net/http/httptest", want: true},

		// Go 非标准库
		{name: "Go external module", lang: "go", pkg: "github.com/foo/bar", want: false},
		{name: "Go gcloud", lang: "go", pkg: "cloud.google.com/go/storage", want: false},

		// Python 标准库
		{name: "Python os", lang: "python", pkg: "os", want: true},
		{name: "Python json", lang: "python", pkg: "json", want: true},
		{name: "Python datetime", lang: "python", pkg: "datetime", want: true},
		{name: "Python collections.abc", lang: "python", pkg: "collections.abc", want: true},

		// Python 非标准库
		{name: "Python requests", lang: "python", pkg: "requests", want: false},
		{name: "Python flask", lang: "python", pkg: "flask", want: false},

		// TypeScript 标准库
		{name: "TS node:fs", lang: "typescript", pkg: "node:fs", want: true},
		{name: "TS node:path", lang: "typescript", pkg: "node:path", want: true},
		{name: "TS @types/node", lang: "typescript", pkg: "@types/node", want: true},

		// TypeScript 非标准库
		{name: "TS lodash", lang: "typescript", pkg: "lodash", want: false},
		{name: "TS react", lang: "typescript", pkg: "react", want: false},

		// Java 标准库
		{name: "Java java.util", lang: "java", pkg: "java.util", want: true},
		{name: "Java java.io", lang: "java", pkg: "java.io", want: true},
		{name: "Java javax.servlet", lang: "java", pkg: "javax.servlet", want: true},
		{name: "Java jdk.internal", lang: "java", pkg: "jdk.internal", want: true},

		// Java 非标准库
		{name: "Java guava", lang: "java", pkg: "com.google.guava/guava", want: false},

		// C# 标准库
		{name: "C# System", lang: "csharp", pkg: "System", want: true},
		{name: "C# System.Text.Json", lang: "csharp", pkg: "System.Text.Json", want: true},
		{name: "C# Microsoft.AspNetCore", lang: "csharp", pkg: "Microsoft.AspNetCore", want: true},

		// C# 非标准库
		{name: "C# Newtonsoft.Json", lang: "csharp", pkg: "Newtonsoft.Json", want: false},

		// Rust 标准库
		{name: "Rust std", lang: "rust", pkg: "std", want: true},
		{name: "Rust core", lang: "rust", pkg: "core", want: true},
		{name: "Rust alloc", lang: "rust", pkg: "alloc", want: true},

		// Rust 非标准库
		{name: "Rust serde", lang: "rust", pkg: "serde", want: false},
		{name: "Rust tokio", lang: "rust", pkg: "tokio", want: false},

		// Ruby 标准库
		{name: "Ruby JSON", lang: "ruby", pkg: "JSON", want: true},
		{name: "Ruby URI", lang: "ruby", pkg: "URI", want: true},

		// Ruby 非标准库
		{name: "Ruby rails", lang: "ruby", pkg: "rails", want: false},

		// Dart 标准库
		{name: "Dart dart:core", lang: "dart", pkg: "dart:core", want: true},
		{name: "Dart dart:io", lang: "dart", pkg: "dart:io", want: true},

		// Dart 非标准库
		{name: "Dart flutter", lang: "dart", pkg: "flutter", want: false},

		// C++ 标准库
		{name: "C++ std::vector", lang: "cpp", pkg: "std::vector", want: true},

		// C++ 非标准库
		{name: "C++ boost::filesystem", lang: "cpp", pkg: "boost::filesystem", want: true},
		{name: "C++ nlohmann/json", lang: "cpp", pkg: "nlohmann/json", want: false},

		// PHP 标准库
		{name: "PHP global namespace", lang: "php", pkg: "\\", want: true},

		// PHP 非标准库
		{name: "PHP symfony", lang: "php", pkg: "symfony/http-kernel", want: false},

		// 未知语言
		{name: "unknown language", lang: "unknown", pkg: "fmt", want: false},
		{name: "empty pkgPath", lang: "go", pkg: "", want: false},
	}

	for _, tt := range tests {
		got := stdlib.IsStdLib(tt.lang, tt.pkg)
		assert.Equal(t, tt.want, got, "TestIsStdLib[%s]", tt.name)
	}
}

func TestSharedStdlibModuleID(t *testing.T) {
	tests := []struct {
		name string
		lang string
		want string
	}{
		{name: "Go", lang: "go", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]"},
		{name: "Python", lang: "python", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:python]::[Origin:ext]"},
		{name: "TypeScript", lang: "typescript", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:typescript]::[Origin:ext]"},
		{name: "Java", lang: "java", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:java]::[Origin:ext]"},
		{name: "C#", lang: "csharp", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:csharp]::[Origin:ext]"},
		{name: "Rust", lang: "rust", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:rust]::[Origin:ext]"},
		{name: "Ruby", lang: "ruby", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:ruby]::[Origin:ext]"},
		{name: "Dart", lang: "dart", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:dart]::[Origin:ext]"},
		{name: "C++", lang: "cpp", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:cpp]::[Origin:ext]"},
		{name: "PHP", lang: "php", want: "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:php]::[Origin:ext]"},
	}
	for _, tt := range tests {
		got := sharedStdlibModuleID(tt.lang)
		assert.Equal(t, tt.want, got, "TestSharedStdlibModuleID[%s]", tt.name)
	}
}

func TestEnsureExternalNode_GoStdlibRoutesToSharedModule(t *testing.T) {
	g := graph_memory.New()

	// Go 标准库 fmt.Println
	symbol := "scip-go gomod fmt v1.0.0 fmt.Println()."
	nodeID := ensureExternalNode(g, symbol, "go", "scip-go")
	assert.Equal(t, "ext::go:fmt::Println", nodeID)

	// 模块节点应是共享的 module::go:stdlib，而非独立的 module::go:fmt
	moduleNode := g.GetNode("NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]")
	require.NotNil(t, moduleNode, "stdlib module node must exist")
	assert.Equal(t, basetypes.KindModule, moduleNode.Kind)
	assert.Equal(t, "stdlib", moduleNode.Name)
	assert.Equal(t, "external::go::fmt", moduleNode.FilePath)
	require.NotNil(t, moduleNode.Meta)
	assert.Equal(t, "fmt", moduleNode.Meta["path"])

	// 独立的 module::go:fmt 不应存在
	assert.Nil(t, g.GetNode("NODE::[module]::[fmt]::[]::[0]::[0]::[Package:fmt]::[Language:go]::[Origin:ext]"), "per-package module node must not exist for stdlib")

	// EdgeDependsOnModule 应指向共享的 stdlib 模块节点
	edges := g.GetOutEdges(nodeID)
	require.Len(t, edges, 1)
	assert.Equal(t, "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]", edges[0].To)
}

func TestEnsureExternalNode_PythonStdlibRoutesToSharedModule(t *testing.T) {
	g := graph_memory.New()

	// Python 标准库 os.getenv
	symbol := "scip-python pypi os 1.0.0 os.getenv()."
	nodeID := ensureExternalNode(g, symbol, "python", "scip-python")
	assert.Equal(t, "ext::python:os::getenv", nodeID)

	// 模块节点是共享的 module::python:stdlib
	sharedNode := g.GetNode("NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:python]::[Origin:ext]")
	require.NotNil(t, sharedNode, "shared stdlib module node must exist")
	assert.Equal(t, "stdlib", sharedNode.Name)

	// 独立模块节点不应存在
	assert.Nil(t, g.GetNode("NODE::[module]::[os]::[]::[0]::[0]::[Package:os]::[Language:python]::[Origin:ext]"))

	// 非标准库仍使用独立模块节点
	symbol2 := "scip-python pypi flask 2.3.0 flask.Flask."
	nodeID2 := ensureExternalNode(g, symbol2, "python", "scip-python")
	assert.Equal(t, "ext::python:flask::Flask", nodeID2)
	assert.NotNil(t, g.GetNode("NODE::[module]::[flask]::[]::[0]::[0]::[Package:flask]::[Language:python]::[Origin:ext]"), "non-stdlib must have per-package module node")
	_ = nodeID2
}

func TestEnsureExternalNode_MultipleGoStdlibsShareOneModuleNode(t *testing.T) {
	g := graph_memory.New()

	// 多个 Go 标准库符号
	_ = ensureExternalNode(g, "scip-go gomod fmt v1.0.0 fmt.Println().", "go", "scip-go")
	_ = ensureExternalNode(g, "scip-go gomod net/http v1.0.0 http.HandleFunc().", "go", "scip-go")
	_ = ensureExternalNode(g, "scip-go gomod encoding/json v1.0.0 json.Marshal().", "go", "scip-go")
	_ = ensureExternalNode(g, "scip-go gomod strings v1.0.0 strings.TrimSpace().", "go", "scip-go")
	_ = ensureExternalNode(g, "scip-go gomod sync v1.0.0 sync.Mutex.Lock().", "go", "scip-go")

	// 共享的 stdlib 模块节点只有一个
	sharedNode := g.GetNode("NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]")
	require.NotNil(t, sharedNode)

	// 不应有独立的 module::go:fmt、module::go:net/http 等
	assert.Nil(t, g.GetNode("NODE::[module]::[fmt]::[]::[0]::[0]::[Package:fmt]::[Language:go]::[Origin:ext]"))
	assert.Nil(t, g.GetNode("NODE::[module]::[http]::[]::[0]::[0]::[Package:net/http]::[Language:go]::[Origin:ext]"))
	assert.Nil(t, g.GetNode("NODE::[module]::[json]::[]::[0]::[0]::[Package:encoding/json]::[Language:go]::[Origin:ext]"))

	// 外部符号节点本身应独立存在（ext:: 节点不受影响）
	assert.NotNil(t, g.GetNode("ext::go:fmt::Println"))
	assert.NotNil(t, g.GetNode("ext::go:net/http::HandleFunc"))

	// 每个 stdlib 符号都有 EdgeDependsOnModule → module::go:stdlib
	for _, extID := range []string{
		"ext::go:fmt::Println",
		"ext::go:net/http::HandleFunc",
		"ext::go:encoding/json::Marshal",
	} {
		edges := g.GetOutEdges(extID)
		require.Len(t, edges, 1, "symbol %s must have exactly one edge", extID)
		assert.Equal(t, "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]", edges[0].To,
			"symbol %s must point to shared stdlib module", extID)
	}
}

func TestEnsureExternalNode_NonStdlibKeepsPerPackageModule(t *testing.T) {
	g := graph_memory.New()

	// 非标准库符号
	_ = ensureExternalNode(g, "scip-go gomod github.com/foo/bar v1.0.0 pkg.Foo().", "go", "scip-go")
	_ = ensureExternalNode(g, "scip-go gomod github.com/foo/baz v1.0.0 pkg.Bar().", "go", "scip-go")

	// 各自使用独立模块节点
	assert.NotNil(t, g.GetNode("NODE::[module]::[bar]::[]::[0]::[0]::[Package:github.com/foo/bar]::[Language:go]::[Origin:ext]"))
	assert.NotNil(t, g.GetNode("NODE::[module]::[baz]::[]::[0]::[0]::[Package:github.com/foo/baz]::[Language:go]::[Origin:ext]"))

	// 不应有共享 stdlib 节点
	assert.Nil(t, g.GetNode("NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]"))
}

func TestEnsureExternalNode_StdlibAndNonStdlibCoexist(t *testing.T) {
	g := graph_memory.New()

	// 标准库 + 非标准库混合
	_ = ensureExternalNode(g, "scip-go gomod fmt v1.0.0 fmt.Println().", "go", "scip-go")
	_ = ensureExternalNode(g, "scip-go gomod github.com/foo/bar v1.0.0 pkg.Foo().", "go", "scip-go")

	// 共享 stdlib 节点
	assert.NotNil(t, g.GetNode("NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]"))
	// 非标准库独立模块节点
	assert.NotNil(t, g.GetNode("NODE::[module]::[bar]::[]::[0]::[0]::[Package:github.com/foo/bar]::[Language:go]::[Origin:ext]"))

	// 验证边指向正确
	stdlibEdges := g.GetOutEdges("ext::go:fmt::Println")
	require.Len(t, stdlibEdges, 1)
	assert.Equal(t, "NODE::[module]::[stdlib]::[]::[0]::[0]::[Package:stdlib]::[Language:go]::[Origin:ext]", stdlibEdges[0].To)

	nonStdlibEdges := g.GetOutEdges("ext::go:github.com/foo/bar::Foo")
	require.Len(t, nonStdlibEdges, 1)
	assert.Equal(t, "NODE::[module]::[bar]::[]::[0]::[0]::[Package:github.com/foo/bar]::[Language:go]::[Origin:ext]", nonStdlibEdges[0].To)
}
