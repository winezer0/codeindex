// Package projectdetect 从文件路径自动推导所属项目标识。
//
// 核心逻辑是向上查找项目配置文件（go.mod、package.json、Cargo.toml 等），
// 将命中的目录名作为 ProjectID 返回，供索引器和匹配器做项目级隔离。
package projectdetect

import (
	"os"
	"path/filepath"
)

// ProjectMarkers 标识项目根目录的配置文件列表。
// 文件路径向上查找时，命中任一标记文件即视为找到项目边界。
// 外部可在 init() 中追加自定义标记以支持更多框架。
var ProjectMarkers = []string{
	"go.mod",         // Go
	"package.json",   // TypeScript / JavaScript / Node.js
	"Cargo.toml",     // Rust
	"pyproject.toml", // Python
	"pom.xml",        // Java / Kotlin (Maven)
	"build.gradle",   // Gradle
	"build.gradle.kts",
	"Gemfile",        // Ruby
	"mix.exs",        // Elixir
	"composer.json",  // PHP
}

// DetectProjectID 从文件路径向上查找项目配置文件，返回项目目录名作为 ProjectID。
// 找到配置文件时取该目录的 basename；未找到时返回空字符串。
func DetectProjectID(filePath string) string {
	dir := filepath.Dir(filePath)
	visited := make(map[string]bool)
	for dir != "." && dir != "/" && !visited[dir] {
		visited[dir] = true
		for _, marker := range ProjectMarkers {
			if fileExists(filepath.Join(dir, marker)) {
				return filepath.Base(dir)
			}
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

// fileExists 报告 path 是否存在且为常规文件。
func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}
