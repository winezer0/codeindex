// Package projectindex 定义项目边界索引和 marker 列表。
package projectindex

// ProjectMarkers 标识项目根目录的配置文件列表。
// Phase0 项目索引扫描时，命中任一标记文件即视为项目边界。
var ProjectMarkers = []string{
	"go.mod",         // Go
	"package.json",   // TypeScript / JavaScript / Node.js
	"Cargo.toml",     // Rust
	"pyproject.toml", // Python
	"pom.xml",        // Java / Kotlin (Maven)
	"build.gradle",   // Gradle
	"build.gradle.kts",
	"Gemfile",       // Ruby
	"mix.exs",       // Elixir
	"composer.json", // PHP
}
