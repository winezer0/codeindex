package stdlib

import (
	"testing"
)

// TestIsStdLib 测试 IsStdLib 函数，验证各种语言的包路径是否能正确识别为标准库。
// 测试用例硬编码，确保结果明确精准。
func TestIsStdLib(t *testing.T) {
	tests := []struct {
		lang     string
		pkgPath  string
		expected bool
	}{
		// 边界条件
		{"", "fmt", false},
		{"unknown", "fmt", false},
		{"go", "", false},

		// Go
		{"go", "fmt", true},
		{"go", "net/http", true},
		{"go", "errors", true},
		{"go", "io", true},
		{"go", "github.com/stretchr/testify", false},
		{"go", "golang.org/x/tools", false},

		// Python
		{"python", "os", true},
		{"python", "os.path", true},
		{"python", "os.path.join", true},
		{"python", "json", true},
		{"python", "importlib", true},
		{"python", "pathlib", true},
		{"python", "asyncio.sleep", true},
		{"python", "requests", false},
		{"python", "django.core", false},

		// JavaScript / TypeScript
		{"javascript", "fs", true},
		{"javascript", "node:fs", true},
		{"javascript", "path", true},
		{"javascript", "fs/promises", true},
		{"javascript", "node:fs/promises", true},
		{"javascript", "express", false},
		{"typescript", "node:path", true},
		{"typescript", "@types/node", true},
		{"typescript", "react", false},

		// Rust
		{"rust", "std", true},
		{"rust", "std::collections::HashMap", true},
		{"rust", "core::fmt", true},
		{"rust", "alloc::vec", true},
		{"rust", "proc_macro::TokenStream", true},
		{"rust", "test::assert", true},
		{"rust", "serde::Deserialize", false},
		{"rust", "tokio::net", false},

		// Java / Kotlin / Scala
		{"java", "java.util.List", true},
		{"java", "javax.servlet.http", true},
		{"java", "jdk.internal", true},
		{"java", "com.sun.net", true},
		{"java", "org.springframework.boot", false},
		{"kotlin", "java.util.Map", true},
		{"kotlin", "kotlinx.coroutines", false},
		{"scala", "javax.inject", true},
		{"scala", "com.example.Foo", false},

		// C# / F#
		{"csharp", "System", true},
		{"csharp", "System.Collections.Generic", true},
		{"csharp", "Microsoft.Extensions.Logging", true},
		{"csharp", "Newtonsoft.Json", false},
		{"fsharp", "System", true},
		{"fsharp", "System.Collections", true},
		{"fsharp", "Newtonsoft.Json", false},

		// Ruby
		{"ruby", "JSON", true},
		{"ruby", "FileUtils", true},
		{"ruby", "rails", false},

		// C++
		{"cpp", "std::vector", true},
		{"cpp", "std::chrono::duration", true},
		{"cpp", "boost::asio", true},
		{"cpp", "folly::String", false},

		// PHP
		{"php", "\\strlen", true},
		{"php", "\\str_replace", true},
		{"php", "App\\Controller", false},

		// Dart
		{"dart", "dart:core", true},
		{"dart", "dart:io", true},
		{"dart", "dart:convert", true},
		{"dart", "package:flutter/material.dart", false},
	}

	for _, tt := range tests {
		t.Run(tt.lang+"_"+tt.pkgPath, func(t *testing.T) {
			actual := IsStdLib(tt.lang, tt.pkgPath)
			if actual != tt.expected {
				t.Errorf("IsStdLib(%q, %q) = %v, expected %v", tt.lang, tt.pkgPath, actual, tt.expected)
			}
		})
	}
}

// TestIsGoStdlib 测试 isGoStdlib 辅助函数。
func TestIsGoStdlib(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"fmt", true},
		{"net/http", true},
		{"github.com/user/repo", false},
		{"golang.org/x/tools", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := isGoStdlib(tt.path); got != tt.expected {
				t.Errorf("isGoStdlib(%q) = %v, expected %v", tt.path, got, tt.expected)
			}
		})
	}
}

// TestIsInStdlibTable 测试 isInStdlibTable 辅助函数。
func TestIsInStdlibTable(t *testing.T) {
	tests := []struct {
		lang     string
		name     string
		expected bool
	}{
		// 无匹配
		{"", "fmt", false},
		{"unknown", "std", false},
		// Go
		{"go", "fmt", true},
		{"go", "os", true},
		{"go", "unknown", false},
		// Python
		{"python", "os", true},
		{"python", "importlib", true},
		{"python", "pathlib", true},
		{"python", "asyncio", true},
		{"python", "requests", false},
		// JavaScript
		{"javascript", "fs", true},
		{"javascript", "buffer", true},
		{"javascript", "express", false},
		// Rust
		{"rust", "std", true},
		{"rust", "core", true},
		{"rust", "alloc", true},
		{"rust", "proc_macro", true},
		{"rust", "test", true},
		{"rust", "serde", false},
		// C#
		{"csharp", "System", true},
		{"csharp", "Microsoft.", true},
		// C++
		{"cpp", "std::", true},
		{"cpp", "boost::", true},
		{"cpp", "folly", false},
	}
	for _, tt := range tests {
		t.Run(tt.lang+"_"+tt.name, func(t *testing.T) {
			if got := isInStdlibTable(tt.lang, tt.name); got != tt.expected {
				t.Errorf("isInStdlibTable(%q, %q) = %v, expected %v", tt.lang, tt.name, got, tt.expected)
			}
		})
	}
}

// TestRustRootModule 测试 rustRootModule 辅助函数。
func TestRustRootModule(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"std::collections::HashMap", "std"},
		{"core::fmt", "core"},
		{"alloc::vec", "alloc"},
		{"std", "std"},
		{"serde::Deserialize", "serde"},
		{"/std/foo", ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := rustRootModule(tt.path); got != tt.expected {
				t.Errorf("rustRootModule(%q) = %q, expected %q", tt.path, got, tt.expected)
			}
		})
	}
}

// TestIsRustStdlib 测试 isRustStdlib 辅助函数。
func TestIsRustStdlib(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"std", true},
		{"core", true},
		{"alloc", true},
		{"proc_macro", true},
		{"test", true},
		{"std::collections::HashMap", true},
		{"core::fmt", true},
		{"alloc::vec::Vec", true},
		{"serde", false},
		{"serde::Deserialize", false},
		{"tokio::net", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := isRustStdlib(tt.path); got != tt.expected {
				t.Errorf("isRustStdlib(%q) = %v, expected %v", tt.path, got, tt.expected)
			}
		})
	}
}

// TestIsPythonStdlib 测试 isPythonStdlib 辅助函数。
func TestIsPythonStdlib(t *testing.T) {
	tests := []struct {
		top      string
		expected bool
	}{
		{"os", true},
		{"os.path", true},
		{"json", true},
		{"requests", false},
		{"django.core", false},
	}
	for _, tt := range tests {
		t.Run(tt.top, func(t *testing.T) {
			if got := isPythonStdlib(tt.top); got != tt.expected {
				t.Errorf("isPythonStdlib(%q) = %v, expected %v", tt.top, got, tt.expected)
			}
		})
	}
}

// TestIsNodeCoreModule 测试 isNodeCoreModule 辅助函数。
func TestIsNodeCoreModule(t *testing.T) {
	tests := []struct {
		spec     string
		expected bool
	}{
		{"fs", true},
		{"node:fs", true},
		{"path", true},
		{"fs/promises", true},
		{"node:fs/promises", true},
		{"node:", false},
		{"", false},
		{"express", false},
	}
	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			if got := isNodeCoreModule(tt.spec); got != tt.expected {
				t.Errorf("isNodeCoreModule(%q) = %v, expected %v", tt.spec, got, tt.expected)
			}
		})
	}
}

// TestHasDottedPrefix 测试 hasDottedPrefix 辅助函数。
func TestHasDottedPrefix(t *testing.T) {
	tests := []struct {
		importPath string
		roots      []string
		expected   bool
	}{
		{"java.util.List", []string{"java", "javax"}, true},
		{"javax.servlet", []string{"java", "javax"}, true},
		{"com.sun.net", []string{"java", "com.sun"}, true},
		{"org.springframework", []string{"java", "javax"}, false},
		{"java", []string{"java"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.importPath, func(t *testing.T) {
			if got := hasDottedPrefix(tt.importPath, tt.roots...); got != tt.expected {
				t.Errorf("hasDottedPrefix(%q, %v) = %v, expected %v", tt.importPath, tt.roots, got, tt.expected)
			}
		})
	}
}

// TestPyTopLevelModule 测试 pyTopLevelModule 辅助函数。
func TestPyTopLevelModule(t *testing.T) {
	tests := []struct {
		importPath string
		expected   string
	}{
		{"os", "os"},
		{"os.path", "os"},
		{"django.core.models", "django"},
	}
	for _, tt := range tests {
		t.Run(tt.importPath, func(t *testing.T) {
			if got := pyTopLevelModule(tt.importPath); got != tt.expected {
				t.Errorf("pyTopLevelModule(%q) = %q, expected %q", tt.importPath, got, tt.expected)
			}
		})
	}
}

// TestHasSepSuffix 测试 hasSepSuffix 辅助函数。
func TestHasSepSuffix(t *testing.T) {
	tests := []struct {
		s        string
		expected bool
	}{
		{"std::", true},
		{"net/", true},
		{"java.", true},
		{"System\\", true},
		{"fmt", false},
	}
	for _, tt := range tests {
		t.Run(tt.s, func(t *testing.T) {
			if got := hasSepSuffix(tt.s); got != tt.expected {
				t.Errorf("hasSepSuffix(%q) = %v, expected %v", tt.s, got, tt.expected)
			}
		})
	}
}

// TestIsStdLibByPrefix 测试 isStdLibByPrefix 辅助函数。
func TestIsStdLibByPrefix(t *testing.T) {
	tests := []struct {
		lang     string
		pkgPath  string
		expected bool
	}{
		// 边界条件
		{"", "fmt", false},
		{"unknown", "std", false},
		// Go
		{"go", "fmt", true},
		{"go", "net/http", true},
		{"go", "github.com/pkg/errors", false},
		// C++
		{"cpp", "std::vector", true},
		{"cpp", "boost::asio", true},
		{"cpp", "folly::String", false},
		// Ruby
		{"ruby", "JSON", true},
		{"ruby", "rails", false},
		// C#
		{"csharp", "System", true},
		{"csharp", "System.Collections", true},
		{"csharp", "Microsoft.Extensions", true},
		{"csharp", "Newtonsoft", false},
		// Java
		{"java", "java.util", true},
		{"java", "org.springframework", false},
		// PHP
		{"php", "\\strlen", true},
		{"php", "App", false},
		// Dart
		{"dart", "dart:core", true},
		{"dart", "dart:convert", true},
		{"dart", "package:flutter", false},
	}
	for _, tt := range tests {
		t.Run(tt.lang+"_"+tt.pkgPath, func(t *testing.T) {
			if got := isStdLibByPrefix(tt.lang, tt.pkgPath); got != tt.expected {
				t.Errorf("isStdLibByPrefix(%q, %q) = %v, expected %v", tt.lang, tt.pkgPath, got, tt.expected)
			}
		})
	}
}
